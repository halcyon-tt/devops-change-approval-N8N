package handlers

import (
	"backend/internal/config"
	"backend/internal/http/middleware"
	"backend/internal/models"
	"backend/internal/repositories"
	"backend/internal/services"
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
)

type AdminChannelHandler struct {
	cfg         config.Config
	channelRepo *repositories.NotificationChannelRepository
	auditRepo   *repositories.ConfigAuditRepository
	crypto      *services.CryptoService
	feishu      *services.FeishuService
}

type UpsertChannelRequest struct {
	Name        string `json:"name"`
	ChannelType string `json:"channel_type"`
	WebhookURL  string `json:"webhook_url"`
	Secret      string `json:"secret"`
	IsEnabled   bool   `json:"is_enabled"`
}

func NewAdminChannelHandler(
	cfg config.Config,
	channelRepo *repositories.NotificationChannelRepository,
	auditRepo *repositories.ConfigAuditRepository,
	crypto *services.CryptoService,
	feishu *services.FeishuService,
) *AdminChannelHandler {
	return &AdminChannelHandler{
		cfg:         cfg,
		channelRepo: channelRepo,
		auditRepo:   auditRepo,
		crypto:      crypto,
		feishu:      feishu,
	}
}

func (h *AdminChannelHandler) ListChannels(c fiber.Ctx) error {
	channels, err := h.channelRepo.ListAll(context.Background())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to load channels"})
	}
	return c.JSON(fiber.Map{"channels": channels})
}

func (h *AdminChannelHandler) CreateChannel(c fiber.Ctx) error {
	var body UpsertChannelRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid request body"})
	}
	if strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Channel name is required"})
	}
	if _, err := services.ValidateWebhookURL(body.WebhookURL, services.DefaultWebhookAllowedHosts); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
	}

	var secretEnc string
	if strings.TrimSpace(body.Secret) != "" {
		if h.crypto == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"message": "ENCRYPTION_MASTER_KEY is required to store channel secret",
			})
		}
		enc, err := h.crypto.Encrypt(strings.TrimSpace(body.Secret))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to encrypt channel secret"})
		}
		secretEnc = enc
	}

	var actorID *string
	if user, ok := middleware.CurrentUserFromContext(c); ok {
		actorID = &user.ID
	}

	created, err := h.channelRepo.Create(context.Background(), models.NotificationChannel{
		Name:            body.Name,
		ChannelType:     body.ChannelType,
		WebhookURL:      body.WebhookURL,
		SecretEnc:       secretEnc,
		KeyVersion:      1,
		IsEnabled:       body.IsEnabled,
		CreatedByUserID: actorID,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to create channel"})
	}

	_ = h.auditRepo.Record(context.Background(), actorID, "notification_channel", created.ID, "created", nil, map[string]any{
		"name":         created.Name,
		"channel_type": created.ChannelType,
		"webhook_url":  created.WebhookURL,
		"has_secret":   created.HasSecret,
		"is_enabled":   created.IsEnabled,
	})

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"channel": created})
}

func (h *AdminChannelHandler) UpdateChannel(c fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Channel id is required"})
	}

	var body UpsertChannelRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid request body"})
	}
	if strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Channel name is required"})
	}
	if _, err := services.ValidateWebhookURL(body.WebhookURL, services.DefaultWebhookAllowedHosts); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": err.Error()})
	}

	oldCh, err := h.channelRepo.FindByID(context.Background(), id)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to query channel"})
	}
	if oldCh == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Channel not found"})
	}

	updateSecret := false
	var secretEnc string
	if strings.TrimSpace(body.Secret) != "" {
		if h.crypto == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"message": "ENCRYPTION_MASTER_KEY is required to store channel secret",
			})
		}
		enc, encErr := h.crypto.Encrypt(strings.TrimSpace(body.Secret))
		if encErr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to encrypt channel secret"})
		}
		secretEnc = enc
		updateSecret = true
	}

	updated, err := h.channelRepo.Update(context.Background(), models.NotificationChannel{
		ID:          id,
		Name:        body.Name,
		ChannelType: body.ChannelType,
		WebhookURL:  body.WebhookURL,
		SecretEnc:   secretEnc,
		IsEnabled:   body.IsEnabled,
	}, updateSecret)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to update channel"})
	}

	var actorID *string
	if user, ok := middleware.CurrentUserFromContext(c); ok {
		actorID = &user.ID
	}
	_ = h.auditRepo.Record(context.Background(), actorID, "notification_channel", updated.ID, "updated", oldCh, map[string]any{
		"name":         updated.Name,
		"channel_type": updated.ChannelType,
		"webhook_url":  updated.WebhookURL,
		"has_secret":   updated.HasSecret,
		"is_enabled":   updated.IsEnabled,
	})

	return c.JSON(fiber.Map{"channel": updated})
}

func (h *AdminChannelHandler) DeleteChannel(c fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Channel id is required"})
	}
	oldCh, _ := h.channelRepo.FindByID(context.Background(), id)
	if err := h.channelRepo.Delete(context.Background(), id); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to delete channel"})
	}

	var actorID *string
	if user, ok := middleware.CurrentUserFromContext(c); ok {
		actorID = &user.ID
	}
	_ = h.auditRepo.Record(context.Background(), actorID, "notification_channel", id, "deleted", oldCh, nil)

	return c.JSON(fiber.Map{"deleted": true})
}

func (h *AdminChannelHandler) TestChannel(c fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	ch, err := h.channelRepo.FindByID(context.Background(), id)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to load channel"})
	}
	if ch == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"message": "Channel not found"})
	}

	var secret string
	if ch.SecretEnc != "" {
		if h.crypto == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "ENCRYPTION_MASTER_KEY is required to decrypt secret"})
		}
		dec, decErr := h.crypto.Decrypt(ch.SecretEnc)
		if decErr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to decrypt channel secret"})
		}
		secret = dec
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	err = h.feishu.SendVerifiedCardTo(ctx, ch.WebhookURL, secret, services.FeishuCardInput{
		Title:      "Auto-PR 通知渠道连通性测试",
		Template:   "blue",
		RepoName:   "system/test",
		BranchName: "main",
		Author:     "auto-pr-admin",
		RiskLevel:  "low",
		StatusText: "测试消息发送成功",
		Summary:    "这是一条来自 Auto-PR 动态通知渠道的连通性验证卡片（已通过防 SSRF 与白名单校验）。",
		ActionText: "无需操作",
		AdminURL:   strings.TrimRight(h.cfg.FrontendURL, "/") + "/admin",
	})
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": err.Error()})
	}
	return c.JSON(fiber.Map{"sent": true})
}

func (h *AdminChannelHandler) ListAuditLogs(c fiber.Ctx) error {
	logs, err := h.auditRepo.ListRecent(context.Background(), 50)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to load audit logs"})
	}
	return c.JSON(fiber.Map{"audit_logs": logs})
}
