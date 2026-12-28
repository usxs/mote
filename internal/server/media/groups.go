package media

import (
	"errors"
	"net/http"
	"strings"

	"github.com/usxs/mote/internal/mediapath"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// ---------------- Media group admin API ----------------

func mediaGroupError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrMediaGroupNameRequired), errors.Is(err, store.ErrMediaGroupNameTooLong):
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_group_name", "分组名称需在 1 到 80 个字符之间")
	case errors.Is(err, store.ErrMediaGroupNameExists):
		httpx.WriteFail(w, http.StatusConflict, "group_name_exists", "分组名称已存在")
	case errors.Is(err, store.ErrMediaGroupUUIDExists):
		httpx.WriteFail(w, http.StatusConflict, "group_uuid_exists", "分组 UUID 已存在")
	case errors.Is(err, store.ErrMediaGroupDefault):
		httpx.WriteFail(w, http.StatusBadRequest, "default_group_undeletable", "默认分组不可删除")
	case errors.Is(err, store.ErrMediaGroupNotEmpty):
		httpx.WriteFail(w, http.StatusConflict, "group_not_empty", "分组内仍有图片，请先移动后再删除")
	default:
		httpx.WriteStoreError(w, err)
	}
}

func (s *Service) HandleAdminListGroups(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	groups, err := st.ListMediaGroups(r.Context())
	if err != nil {
		mediaGroupError(w, err)
		return
	}
	httpx.WriteOK(w, groups, nil)
}

type mediaGroupCreateReq struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

func (s *Service) HandleAdminCreateGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req mediaGroupCreateReq
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		mediaGroupError(w, store.ErrMediaGroupNameRequired)
		return
	}
	uuid := mediapath.NormalizeUUID(req.UUID)
	if uuid == "" {
		generated, err := mediapath.NewUUID()
		if err != nil {
			httpx.WriteFail(w, http.StatusInternalServerError, "uuid_failed", "生成分组 UUID 失败")
			return
		}
		uuid = generated
	}
	if uuid == mediapath.DefaultGroup || !mediapath.ValidUUID(uuid) {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_group_uuid", "UUID 需为标准 8-4-4-4-12 十六进制格式")
		return
	}
	group, err := st.CreateMediaGroup(r.Context(), name, uuid)
	if err != nil {
		mediaGroupError(w, err)
		return
	}
	httpx.WriteCreated(w, group)
}

type mediaGroupUpdateReq struct {
	Name *string `json:"name"`
	UUID *string `json:"uuid"`
}

func (s *Service) HandleAdminUpdateGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "分组 ID 无效")
		return
	}
	current, err := st.GetMediaGroup(r.Context(), id)
	if err != nil {
		mediaGroupError(w, err)
		return
	}
	var req mediaGroupUpdateReq
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	if req.UUID != nil && mediapath.NormalizeUUID(*req.UUID) != current.UUID {
		httpx.WriteFail(w, http.StatusBadRequest, "group_uuid_immutable", "分组 UUID 创建后不可修改")
		return
	}
	if req.Name == nil {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_group_name", "分组名称不能为空")
		return
	}
	group, err := st.UpdateMediaGroupName(r.Context(), id, *req.Name)
	if err != nil {
		mediaGroupError(w, err)
		return
	}
	httpx.WriteOK(w, group, nil)
}

func (s *Service) HandleAdminDeleteGroup(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "分组 ID 无效")
		return
	}
	if err := st.DeleteMediaGroup(r.Context(), id); err != nil {
		mediaGroupError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true}, nil)
}

// ---------------- Move media ----------------

type mediaMoveReq struct {
	IDs           []int64 `json:"ids"`
	MediaIDs      []int64 `json:"media_ids"`
	GroupID       int64   `json:"group_id"`
	TargetGroupID *int64  `json:"target_group_id"`
	GroupUUID     string  `json:"group_uuid"`
}

// handleAdminMoveMedia changes group membership only. Media URLs are stable,
// so moving never rewrites files or references in posts and settings.
func (s *Service) HandleAdminMove(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req mediaMoveReq
	if !httpx.DecodeJSON(w, r, &req, 64<<10) {
		return
	}
	ids := append([]int64{}, req.IDs...)
	ids = append(ids, req.MediaIDs...)
	if len(ids) == 0 {
		httpx.BadRequest(w, "请选择要移动的图片")
		return
	}
	seenIDs := map[int64]bool{}
	uniqueIDs := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			httpx.BadRequest(w, "媒体 ID 无效")
			return
		}
		if !seenIDs[id] {
			seenIDs[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}
	groupID := req.GroupID
	if groupID == 0 && req.TargetGroupID != nil {
		groupID = *req.TargetGroupID
	}
	var target *store.MediaGroup
	var err error
	if strings.TrimSpace(req.GroupUUID) != "" {
		target, err = st.GetMediaGroupByUUID(r.Context(), mediapath.NormalizeUUID(req.GroupUUID))
	} else {
		if groupID <= 0 {
			httpx.BadRequest(w, "目标分组无效")
			return
		}
		target, err = st.GetMediaGroup(r.Context(), groupID)
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteFail(w, http.StatusNotFound, "group_not_found", "目标分组不存在")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}

	moveIDs := make([]int64, 0, len(uniqueIDs))
	skipped := 0
	for _, id := range uniqueIDs {
		media, err := st.GetMedia(r.Context(), id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				httpx.WriteFail(w, http.StatusNotFound, "media_not_found", "图片不存在")
				return
			}
			httpx.WriteStoreError(w, err)
			return
		}
		if media.GroupID == target.ID {
			skipped++
			continue
		}
		moveIDs = append(moveIDs, media.ID)
	}
	moved := 0
	if len(moveIDs) > 0 {
		n, err := st.MoveMediaToGroup(r.Context(), moveIDs, target.ID)
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		moved = int(n)
	}
	movedItems := make([]*store.Media, 0, moved)
	if moved > 0 {
		for _, id := range moveIDs {
			if updated, err := st.GetMedia(r.Context(), id); err == nil && updated.GroupID == target.ID {
				movedItems = append(movedItems, updated)
			}
		}
	}
	httpx.WriteOK(w, map[string]any{
		"moved":   moved,
		"skipped": skipped,
		"items":   movedItems,
	}, nil)
}
