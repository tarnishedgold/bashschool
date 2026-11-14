package httpapi

import (
	"bashkir-school/backend/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *Handler) community(c *gin.Context) {
	result, err := h.app.Community(c.Request.Context(), parameters(c))
	respond(c, result, err)
}
func (h *Handler) voteTranslation(c *gin.Context) {
	var in service.VoteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, 400, "BAD_REQUEST", err.Error())
		return
	}
	result, err := h.app.VoteTranslation(c.Request.Context(), parameters(c), in)
	respond(c, result, err)
}
func (h *Handler) vocabulary(c *gin.Context) {
	result, err := h.app.Vocabulary(c.Request.Context(), parameters(c))
	respond(c, result, err)
}
func (h *Handler) repeatVocabulary(c *gin.Context) {
	var in service.ReviewInput
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, 400, "BAD_REQUEST", err.Error())
		return
	}
	result, err := h.app.RepeatVocabulary(c.Request.Context(), parameters(c), in)
	respond(c, result, err)
}

func (h *Handler) vocabularyPractice(c *gin.Context) {
	result, err := h.app.VocabularyPractice(c.Request.Context(), parameters(c))
	respond(c, result, err)
}
