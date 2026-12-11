package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/store"
)

// The CLI is intentionally independent from the HTTP setup form, but accepts
// exactly the same username shape so an account edited here still works there.
var cliUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

const cliUsage = `用法: mote admin <命令> [选项]

命令:
  status                 显示数据库、管理员账号与 2FA 状态
  set-username <用户名>   修改管理员用户名
  set-password           修改管理员密码
  disable-2fa            关闭管理员两步验证并清除恢复码

选项:
  --data-dir DIR         数据目录（默认 ./data 或 MOTE_DATA_DIR）
  --admin NAME           指定要修改的管理员（存在多个管理员时必填）
  --username NAME        set-username 的新用户名；其他命令用作 --admin 的别名
  --stdin                从标准输入读取新密码（供安装脚本使用）

修改账户或关闭 2FA 后，该管理员的全部登录会话都会失效。
`

func runAdmin(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(cliUsage)
		return nil
	}
	command := args[0]
	switch command {
	case "status", "list", "set-username", "set-password", "disable-2fa":
	default:
		return fmt.Errorf("未知命令 %q\n\n%s", command, cliUsage)
	}

	fs := flag.NewFlagSet("mote admin "+command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data-dir", "", "data directory")
	adminName := fs.String("admin", "", "administrator to modify")
	username := fs.String("username", "", "new username for set-username, or administrator to modify")
	passwordStdin := fs.Bool("stdin", false, "read the new password from stdin")
	if err := fs.Parse(normalizeAdminArgs(args[1:])); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	selector := strings.TrimSpace(*adminName)
	newUsername := strings.TrimSpace(*username)
	if command == "set-username" {
		selector = strings.TrimSpace(*adminName)
		if len(fs.Args()) > 0 {
			newUsername = strings.TrimSpace(fs.Args()[0])
		}
	} else if selector == "" {
		selector = strings.TrimSpace(*username)
	}
	if *dataDir != "" {
		if err := os.Setenv("MOTE_DATA_DIR", *dataDir); err != nil {
			return fmt.Errorf("设置 MOTE_DATA_DIR: %w", err)
		}
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("加载配置: %w", err)
	}
	if !cfg.Initialized {
		return fmt.Errorf("实例尚未初始化，请先打开后台完成安装向导（数据目录: %s）", cfg.DataDir)
	}
	st, err := store.Open(cfg.Database, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("打开数据库: %w", err)
	}
	defer st.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	switch command {
	case "status", "list":
		return adminStatus(ctx, st, cfg)
	case "set-username":
		return adminSetUsername(ctx, st, selector, newUsername)
	case "set-password":
		return adminSetPassword(ctx, st, selector, *passwordStdin)
	case "disable-2fa":
		return adminDisableTOTP(ctx, st, selector)
	}
	return nil
}

func adminStatus(ctx context.Context, st *store.Store, cfg *config.Config) error {
	accounts, err := st.ListAdmins(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("数据目录: %s\n", cfg.DataDir)
	fmt.Printf("数据库: %s\n", cfg.Database.Driver)
	if len(accounts) == 0 {
		fmt.Println("管理员: 尚未创建")
		return nil
	}
	fmt.Println("管理员:")
	for _, account := range accounts {
		totp := "已关闭"
		if account.TOTPEnabled {
			totp = "已开启"
		}
		fmt.Printf("  %s  2FA: %s\n", account.Username, totp)
	}
	return nil
}

func adminSetUsername(ctx context.Context, st *store.Store, selector, username string) error {
	if !cliUsernamePattern.MatchString(username) {
		return fmt.Errorf("用户名需为 3-32 位字母、数字或 _ . -")
	}
	admin, err := resolveAdmin(ctx, st, selector)
	if err != nil {
		return err
	}
	if existing, err := st.AdminByUsername(ctx, username); err == nil && existing.ID != admin.ID {
		return fmt.Errorf("用户名 %q 已被占用", username)
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err := st.UpdateAdminUsername(ctx, admin.ID, username); err != nil {
		return fmt.Errorf("修改用户名: %w", err)
	}
	if err := st.DeleteSessionsForAdmin(ctx, admin.ID); err != nil {
		return fmt.Errorf("注销旧会话: %w", err)
	}
	fmt.Printf("用户名已修改为 %s，现有登录会话已失效。\n", username)
	return nil
}

func adminSetPassword(ctx context.Context, st *store.Store, username string, fromStdin bool) error {
	admin, err := resolveAdmin(ctx, st, username)
	if err != nil {
		return err
	}
	password, err := readNewPassword(fromStdin)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return fmt.Errorf("生成密码哈希: %w", err)
	}
	if err := st.UpdateAdminPassword(ctx, admin.ID, string(hash)); err != nil {
		return fmt.Errorf("修改密码: %w", err)
	}
	if err := st.DeleteSessionsForAdmin(ctx, admin.ID); err != nil {
		return fmt.Errorf("注销旧会话: %w", err)
	}
	fmt.Printf("管理员 %s 的密码已修改，现有登录会话已失效。\n", admin.Username)
	return nil
}

func adminDisableTOTP(ctx context.Context, st *store.Store, username string) error {
	admin, err := resolveAdmin(ctx, st, username)
	if err != nil {
		return err
	}
	if !admin.TOTPEnabled {
		fmt.Printf("管理员 %s 当前未开启 2FA，无需操作。\n", admin.Username)
		return nil
	}
	if err := st.UpdateAdminTOTP(ctx, admin.ID, "", false, "[]"); err != nil {
		return fmt.Errorf("关闭 2FA: %w", err)
	}
	if err := st.DeleteSessionsForAdmin(ctx, admin.ID); err != nil {
		return fmt.Errorf("注销旧会话: %w", err)
	}
	fmt.Printf("管理员 %s 的 2FA 已关闭，恢复码已清除，现有登录会话已失效。\n", admin.Username)
	return nil
}

// normalizeAdminArgs lets users put positional values (the new username in
// "set-username NAME --data-dir DIR") before flags. The standard flag package
// stops parsing at the first positional argument otherwise.
func normalizeAdminArgs(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		if arg == "-stdin" || arg == "--stdin" || arg == "-h" || arg == "--help" ||
			strings.ContainsRune(arg, '=') {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...)
}

func resolveAdmin(ctx context.Context, st *store.Store, username string) (*store.Admin, error) {
	if username != "" {
		admin, err := st.AdminByUsername(ctx, username)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("管理员 %q 不存在", username)
		}
		return admin, err
	}
	accounts, err := st.ListAdmins(ctx)
	if err != nil {
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, fmt.Errorf("尚未创建管理员账号")
	}
	if len(accounts) > 1 {
		return nil, fmt.Errorf("存在多个管理员，请使用 --username 指定")
	}
	return st.AdminByID(ctx, accounts[0].ID)
}

func readNewPassword(fromStdin bool) (string, error) {
	reader := bufio.NewReader(os.Stdin)
	if fromStdin {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("读取密码: %w", err)
		}
		password := strings.TrimRight(line, "\r\n")
		if err := validateCLIPassword(password); err != nil {
			return "", err
		}
		return password, nil
	}
	fmt.Fprint(os.Stderr, "新密码（输入内容会显示）: ")
	first, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取密码: %w", err)
	}
	fmt.Fprint(os.Stderr, "再次输入新密码: ")
	second, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取密码: %w", err)
	}
	password := strings.TrimRight(first, "\r\n")
	if password != strings.TrimRight(second, "\r\n") {
		return "", fmt.Errorf("两次输入的密码不一致")
	}
	if err := validateCLIPassword(password); err != nil {
		return "", err
	}
	return password, nil
}

func validateCLIPassword(password string) error {
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return fmt.Errorf("密码至少 8 个字符，且不能超过 72 字节（一个中文字符约占 3 字节）")
	}
	return nil
}
