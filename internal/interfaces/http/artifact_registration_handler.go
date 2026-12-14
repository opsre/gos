package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"gos/internal/application/usecase"
	"gos/internal/domain/artifact"
)

type ArtifactHandler struct{ manager *usecase.ArtifactManager }

func NewArtifactHandler(manager *usecase.ArtifactManager) *ArtifactHandler {
	return &ArtifactHandler{manager: manager}
}

func (h *ArtifactHandler) RegisterRoutes(router gin.IRouter) {
	router.POST("/api/v2/apps/:app/artifact-registrations", h.Register)
	router.GET("/api/v2/apps/:app/artifacts/:id/origins", h.Origins)
	router.GET("/api/v2/apps/:app/artifacts", h.Catalog)
	router.GET("/api/v2/artifact-apps", h.Apps)
}

type ArtifactRegistrationRequest struct {
	Source  ArtifactSourceRequest   `json:"source" binding:"required"`
	Outputs []ArtifactOutputRequest `json:"outputs" binding:"required"`
}

type ArtifactSourceRequest struct {
	Kind      string `json:"kind" binding:"required" enums:"ci,external"`
	AttemptID string `json:"attemptId,omitempty"`
	BatchID   string `json:"batchId,omitempty"`
	Revision  string `json:"revision,omitempty"`
}

type ArtifactOutputRequest struct {
	Name          string `json:"name" binding:"required"`
	Type          string `json:"type" binding:"required" enums:"image,file"`
	RepositoryID  string `json:"repositoryId" binding:"required"`
	Version       string `json:"version,omitempty"`
	Path          string `json:"path,omitempty"`
	Digest        string `json:"digest,omitempty"`
	Platform      string `json:"platform,omitempty"`
	ObjectKey     string `json:"objectKey,omitempty"`
	ObjectVersion string `json:"objectVersion,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	Format        string `json:"format,omitempty"`
	SizeBytes     *int64 `json:"sizeBytes,omitempty"`
}

type ArtifactOutputResult struct {
	OriginID   string `json:"originId"`
	ArtifactID string `json:"artifactId,omitempty"`
	LocationID string `json:"locationId,omitempty"`
	State      string `json:"state"`
}
type ArtifactRegistrationResponse struct {
	ID      string                          `json:"id"`
	Outputs map[string]ArtifactOutputResult `json:"outputs"`
}

func (o ArtifactOutputRequest) output() (artifact.Output, error) {
	switch artifact.Kind(o.Type) {
	case artifact.Image:
		if o.ObjectKey != "" || o.ObjectVersion != "" || o.SHA256 != "" || o.Format != "" || o.SizeBytes != nil {
			return artifact.Output{}, artifact.ErrInvalid
		}
		return (artifact.ImageDeclaration{Name: o.Name, RepositoryID: o.RepositoryID, Path: o.Path, Tag: o.Version, Digest: o.Digest, Platform: o.Platform}).Output()
	case artifact.File:
		if o.Path != "" || o.Digest != "" || o.Platform != "" {
			return artifact.Output{}, artifact.ErrInvalid
		}
		return (artifact.FileDeclaration{Name: o.Name, RepositoryID: o.RepositoryID, ObjectKey: o.ObjectKey, ObjectVersion: o.ObjectVersion, Version: o.Version, SHA256: o.SHA256, Format: o.Format, SizeBytes: o.SizeBytes}).Output()
	default:
		return artifact.Output{}, artifact.ErrInvalid
	}
}

func (req ArtifactRegistrationRequest) registration(app, key string) (artifact.Registration, error) {
	s := req.Source
	source := artifact.Source{Kind: artifact.SourceKind(s.Kind), Revision: s.Revision}
	switch {
	case source.Kind == artifact.CI && s.BatchID == "":
		source.ID = s.AttemptID
	case source.Kind == artifact.External && s.AttemptID == "":
		source.ID = s.BatchID
	default:
		return artifact.Registration{}, artifact.ErrInvalid
	}
	r := artifact.Registration{ApplicationID: app, RequestKey: key, Source: source}
	for _, item := range req.Outputs {
		o, err := item.output()
		if err != nil {
			return artifact.Registration{}, err
		}
		r.Outputs = append(r.Outputs, o)
	}
	return r, nil
}

// Register godoc
// @Summary 登记具名制品（仅登记，不触发部署）
// @Description CI 使用 attemptId，外部登记使用 batchId。一次 1-100 项。重放前复核授权，缺摘要只保留声明。
// @Tags ArtifactsV2
// @Accept json
// @Produce json
// @Param app path string true "应用 ID"
// @Param Idempotency-Key header string true "同一主体和应用内唯一的请求键"
// @Param request body ArtifactRegistrationRequest true "制品来源与具名产出"
// @Success 200 {object} ArtifactRegistrationResponse
// @Failure 400 {object} map[string]string "输入不合法"
// @Failure 401 {object} map[string]string "未登录"
// @Failure 403 {object} map[string]string "无应用、仓库或上报权限"
// @Failure 404 {object} map[string]string "应用不可见"
// @Failure 409 {object} map[string]string "请求或产出冲突"
// @Failure 500 {object} map[string]string "登记失败"
// @Router /api/v2/apps/{app}/artifact-registrations [post]
func (h *ArtifactHandler) Register(c *gin.Context) {
	actor, ok := getCurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	var req ArtifactRegistrationRequest
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	dec.DisallowUnknownFields()
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
		writeArtifactError(c, artifact.ErrInvalid)
		return
	}
	input, err := req.registration(c.Param("app"), keys[0])
	if err != nil {
		writeArtifactError(c, err)
		return
	}
	receipt, err := h.manager.Register(c.Request.Context(), actor, input)
	if err != nil {
		writeArtifactError(c, err)
		return
	}
	resp := ArtifactRegistrationResponse{ID: receipt.ID, Outputs: make(map[string]ArtifactOutputResult, len(receipt.Results))}
	for _, r := range receipt.Results {
		resp.Outputs[r.Name] = ArtifactOutputResult{OriginID: r.OriginID, ArtifactID: r.ArtifactID, LocationID: r.LocationID, State: string(r.State)}
	}
	c.JSON(http.StatusOK, resp)
}

func writeArtifactError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, artifact.ErrInvalid):
		c.JSON(400, gin.H{"error": "invalid artifact input"})
	case errors.Is(err, usecase.ErrArtifactForbidden):
		c.JSON(403, gin.H{"error": "artifact operation denied"})
	case errors.Is(err, artifact.ErrNotFound):
		c.JSON(404, gin.H{"error": "not found"})
	case errors.Is(err, artifact.ErrConflict):
		c.JSON(409, gin.H{"error": "artifact registration conflict"})
	default:
		c.JSON(500, gin.H{"error": "artifact operation failed"})
	}
}

type ArtifactOriginResponse struct {
	State      string                `json:"state"`
	ID         string                `json:"id"`
	ArtifactID string                `json:"artifactId"`
	LocationID string                `json:"locationId"`
	ActorID    string                `json:"actorId"`
	Source     ArtifactSourceRequest `json:"source"`
	Output     ArtifactOutputRequest `json:"output"`
	CreatedAt  string                `json:"createdAt"`
}

type ArtifactOriginsPage struct {
	Items []ArtifactOriginResponse `json:"items"`
	Next  string                   `json:"next,omitempty"`
}

func toOriginResponse(o artifact.Origin) ArtifactOriginResponse {
	src := ArtifactSourceRequest{Kind: string(o.Source.Kind), Revision: o.Source.Revision}
	if o.Source.Kind == artifact.CI {
		src.AttemptID = o.Source.ID
	} else {
		src.BatchID = o.Source.ID
	}
	d := o.Output
	item := ArtifactOutputRequest{Name: d.Name, Type: string(d.Kind), RepositoryID: d.Location.RepositoryID, Version: d.Version}
	if d.Kind == artifact.Image {
		item.Platform, item.Path = d.Platform, d.Location.Path
		if d.SHA256 != "" {
			item.Digest = "sha256:" + d.SHA256
		}
	} else {
		item.ObjectKey, item.ObjectVersion, item.Format, item.SHA256, item.SizeBytes = d.Location.Path, d.Location.ObjectVersion, d.Format, d.SHA256, d.SizeBytes
	}
	return ArtifactOriginResponse{ID: o.ID, ArtifactID: o.ArtifactID, LocationID: o.LocationID, ActorID: o.ActorID, Source: src, Output: item, CreatedAt: o.CreatedAt.UTC().Format(time.RFC3339Nano)}
}

// Origins godoc
// @Summary 按制品 ID 追溯产出、版本声明与位置
// @Tags ArtifactsV2
// @Produce json
// @Param app path string true "应用 ID"
// @Param id path string true "制品 ID"
// @Param after query string false "上一页 next"
// @Param limit query int false "每页数量" minimum(1) maximum(100) default(20)
// @Success 200 {object} ArtifactOriginsPage
// @Failure 400,401,403,404,500 {object} map[string]string
// @Router /api/v2/apps/{app}/artifacts/{id}/origins [get]
func (h *ArtifactHandler) Origins(c *gin.Context) {
	actor, ok := getCurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil {
		writeArtifactError(c, artifact.ErrInvalid)
		return
	}
	items, next, err := h.manager.Origins(c.Request.Context(), actor, c.Param("app"), c.Param("id"), c.Query("after"), limit)
	if err != nil {
		writeArtifactError(c, err)
		return
	}
	h.page(c, items, next)
}

func (h *ArtifactHandler) page(c *gin.Context, items []artifact.Origin, next string) {
	actor, _ := getCurrentUser(c)
	states, err := h.manager.CatalogStates(c.Request.Context(), actor, c.Param("app"), items)
	if err != nil {
		writeArtifactError(c, err)
		return
	}
	resp := ArtifactOriginsPage{Items: make([]ArtifactOriginResponse, 0, len(items)), Next: next}
	for _, o := range items {
		item := toOriginResponse(o)
		item.State = states[o.ID]
		resp.Items = append(resp.Items, item)
	}
	c.JSON(http.StatusOK, resp)
}

// Apps godoc
// @Summary 可查询制品的已绑定应用
// @Tags ArtifactsV2
// @Produce json
// @Success 200 {object} map[string]string
// @Failure 401,500 {object} map[string]string
// @Router /api/v2/artifact-apps [get]
func (h *ArtifactHandler) Apps(c *gin.Context) {
	actor, ok := getCurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{"error": "unauthorized"})
		return
	}
	apps, err := h.manager.CatalogApps(c.Request.Context(), actor)
	if err != nil {
		writeArtifactError(c, err)
		return
	}
	c.JSON(200, apps)
}

// Catalog godoc
// @Summary 按应用过滤具名制品及待补证声明
// @Tags ArtifactsV2
// @Produce json
// @Param app path string true "应用 ID"
// @Param type query string false "制品类型" Enums(image,file)
// @Param source query string false "来源" Enums(ci,external)
// @Param version query string false "版本标签（精确匹配）"
// @Param after query string false "上一页 next"
// @Param limit query int false "每页数量" minimum(1) maximum(100) default(20)
// @Success 200 {object} ArtifactOriginsPage
// @Failure 400,401,403,404,500 {object} map[string]string
// @Router /api/v2/apps/{app}/artifacts [get]
func (h *ArtifactHandler) Catalog(c *gin.Context) {
	actor, ok := getCurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{"error": "unauthorized"})
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil {
		writeArtifactError(c, artifact.ErrInvalid)
		return
	}
	items, next, err := h.manager.Catalog(c.Request.Context(), actor, c.Param("app"), artifact.Filter{Kind: artifact.Kind(c.Query("type")), Source: artifact.SourceKind(c.Query("source")), Version: c.Query("version"), After: c.Query("after"), Limit: limit})
	if err != nil {
		writeArtifactError(c, err)
		return
	}
	h.page(c, items, next)
}
