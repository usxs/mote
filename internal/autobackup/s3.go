package autobackup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const defaultS3PartSize int64 = 8 << 20

// S3Remote is an S3-compatible backup target using official SigV4 signing and
// streaming multipart uploads from the AWS SDK.
type S3Remote struct {
	cfg      S3Config
	client   *s3.Client
	partSize int64
}

type s3RemoteOptions struct {
	PartSize    int64
	MaxAttempts int
	HTTPClient  *http.Client
}

func NewS3Remote(cfg S3Config) (*S3Remote, error) {
	return newS3Remote(cfg, s3RemoteOptions{})
}

func newS3Remote(cfg S3Config, opt s3RemoteOptions) (*S3Remote, error) {
	if cfg.Endpoint == "" {
		return nil, errors.New("S3 Endpoint 不能为空")
	}
	if cfg.Region == "" {
		cfg.Region = DefaultS3Region
	}
	if cfg.Prefix == "" {
		cfg.Prefix = DefaultS3Prefix
	}
	partSize := opt.PartSize
	if partSize == 0 {
		partSize = defaultS3PartSize
	}
	if partSize < manager.MinUploadPartSize {
		partSize = manager.MinUploadPartSize
	}
	client := opt.HTTPClient
	if client == nil {
		client = newRemoteHTTPClient()
	}
	awsCfg := aws.Config{
		Region:      cfg.Region,
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, cfg.SessionToken),
		HTTPClient:  client,
	}
	if opt.MaxAttempts > 0 {
		awsCfg.RetryMaxAttempts = opt.MaxAttempts
	}
	cli := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(strings.TrimRight(cfg.Endpoint, "/"))
		o.UsePathStyle = cfg.UsePathStyle()
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	return &S3Remote{cfg: cfg, client: cli, partSize: partSize}, nil
}

func (s *S3Remote) sanitizeSecretFields(err error) string {
	return SanitizeString(err.Error(), s.cfg.SecretKey, s.cfg.SessionToken, s.cfg.AccessKey)
}

func (s *S3Remote) wrapError(action string, err error) error {
	if err == nil {
		return nil
	}
	detail := s.sanitizeSecretFields(err)
	lower := strings.ToLower(detail)
	switch {
	case strings.Contains(lower, "nosuchbucket") || strings.Contains(lower, "statuscode: 404") || strings.Contains(lower, "status code: 404"):
		return fmt.Errorf("S3 %s失败：Bucket 不存在或 Endpoint 配置错误（%s）", action, detail)
	case strings.Contains(lower, "accessdenied") || strings.Contains(lower, "invalidaccesskeyid") ||
		strings.Contains(lower, "signaturedoesnotmatch") || strings.Contains(lower, "statuscode: 403") || strings.Contains(lower, "status code: 403"):
		return fmt.Errorf("S3 %s失败：认证失败或没有权限（%s）", action, detail)
	case strings.Contains(lower, "authorizationheadermalformed"):
		return fmt.Errorf("S3 %s失败：签名认证失败，请检查 Access Key、Secret Key 和 Region（%s）", action, detail)
	default:
		return fmt.Errorf("S3 %s失败：%s", action, detail)
	}
}

func (s *S3Remote) Upload(ctx context.Context, localPath, name string) error {
	if !ManagedName(name) {
		return errors.New("备份文件名无效")
	}
	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("读取本地备份失败：%v", err)
	}
	defer f.Close()
	uploader := manager.NewUploader(s.client, func(u *manager.Uploader) {
		u.PartSize = s.partSize
		u.Concurrency = 1
		u.LeavePartsOnError = false
	})
	key := s.cfg.Prefix + name
	_, err = uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.cfg.Bucket),
		Key:         aws.String(key),
		Body:        f,
		ContentType: aws.String("application/zip"),
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.wrapError("上传", err)
	}
	return nil
}

func (s *S3Remote) ListBackups(ctx context.Context) ([]string, error) {
	paginator := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.cfg.Bucket),
		Prefix: aws.String(s.cfg.Prefix),
	})
	var out []string
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, s.wrapError("读取远程备份列表", err)
		}
		for _, obj := range page.Contents {
			key := aws.ToString(obj.Key)
			if !strings.HasPrefix(key, s.cfg.Prefix) {
				continue
			}
			rel := strings.TrimPrefix(key, s.cfg.Prefix)
			if strings.Contains(rel, "/") || !ManagedName(rel) {
				continue
			}
			out = append(out, rel)
		}
	}
	return out, nil
}

func (s *S3Remote) DeleteBackup(ctx context.Context, name string) error {
	if !ManagedName(name) {
		return errors.New("备份文件名无效")
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.cfg.Bucket),
		Key:    aws.String(s.cfg.Prefix + name),
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.wrapError("删除远程备份", err)
	}
	return nil
}

func (s *S3Remote) deleteBestEffort(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.cfg.Bucket),
		Key:    aws.String(key),
	})
}

// Test checks the bucket and uploads/deletes a random probe object.
func (s *S3Remote) Test(ctx context.Context) error {
	if _, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.cfg.Bucket),
	}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.wrapError("检查 Bucket", err)
	}
	probeKey := s.cfg.Prefix + ".mote-probe-" + randomHex(10) + ".tmp"
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.cfg.Bucket),
		Key:    aws.String(probeKey),
		Body:   bytes.NewReader([]byte("mote-s3-probe-" + randomHex(8))),
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.wrapError("上传探测对象", err)
	}
	defer s.deleteBestEffort(probeKey)
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.cfg.Bucket),
		Key:    aws.String(probeKey),
	}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.wrapError("清理探测对象", err)
	}
	return nil
}
