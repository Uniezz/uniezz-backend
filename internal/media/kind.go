package media

import (
	"maps"
	"slices"
)

type Kind string

const (
	KindAvatar Kind = "avatar"
	KindBanner Kind = "banner"
	KindFeed   Kind = "feed"
	KindChat   Kind = "chat"
	KindExam   Kind = "exam"
	KindDorm   Kind = "dorm"

	KindGroupAvatar Kind = "group_avatar"
	KindStudentID   Kind = "student_id"

	KindCampaign    Kind = "campaign"
	KindLinkPreview Kind = "link_preview"
)

const (
	avatarMaxSize      = 5 << 20
	gifMaxSize         = 2 << 20
	imageMaxSize       = 10 << 20
	documentMaxSize    = 20 << 20
	linkPreviewMaxSize = 1 << 20
)

type kindRule struct {
	prefix   string
	public   bool
	maxSizes map[string]int64
}

func (r kindRule) maxSize() int64 {
	var largest int64
	for _, size := range r.maxSizes {
		largest = max(largest, size)
	}
	return largest
}

const gifType = "image/gif"

var (
	imageTypes    = []string{"image/jpeg", "image/png", "image/webp"}
	documentTypes = []string{
		"application/pdf",
		"application/msword",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.ms-excel",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/vnd.ms-powerpoint",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"text/plain",
		"text/markdown",
		"application/zip",
	}
)

var kindRules = map[Kind]kindRule{
	KindAvatar: {prefix: "avatars", public: true, maxSizes: join(sizes(avatarMaxSize, imageTypes...), sizes(gifMaxSize, gifType))},
	KindBanner: {prefix: "banners", public: true, maxSizes: sizes(imageMaxSize, imageTypes...)},
	KindFeed:   {prefix: "feed", public: true, maxSizes: sizes(imageMaxSize, imageTypes...)},
	KindChat:   {prefix: "chat", maxSizes: join(sizes(imageMaxSize, imageTypes...), sizes(documentMaxSize, documentTypes...))},
	KindDorm:   {prefix: "dorms", public: true, maxSizes: sizes(imageMaxSize, imageTypes...)},
	KindExam:   {prefix: "exams", maxSizes: join(sizes(imageMaxSize, imageTypes...), sizes(documentMaxSize, "application/pdf"))},

	KindGroupAvatar: {prefix: "group-avatars", public: true, maxSizes: sizes(avatarMaxSize, imageTypes...)},
	KindCampaign:    {prefix: "campaigns", public: true, maxSizes: sizes(avatarMaxSize, imageTypes...)},
	KindStudentID:   {prefix: "student-ids", maxSizes: sizes(imageMaxSize, imageTypes...)},
	KindLinkPreview: {prefix: "link-previews", maxSizes: sizes(linkPreviewMaxSize, imageTypes...)},
}

var extensions = map[string]string{
	"image/jpeg":         ".jpg",
	"image/png":          ".png",
	"image/webp":         ".webp",
	gifType:              ".gif",
	"application/pdf":    ".pdf",
	"application/msword": ".doc",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
	"application/vnd.ms-excel": ".xls",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.ms-powerpoint":                                             ".ppt",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
	"text/plain":      ".txt",
	"text/markdown":   ".md",
	"application/zip": ".zip",
}

func IsImage(contentType string) bool {
	return slices.Contains(imageTypes, contentType)
}

func sizes(maxSize int64, contentTypes ...string) map[string]int64 {
	out := make(map[string]int64, len(contentTypes))
	for _, contentType := range contentTypes {
		out[contentType] = maxSize
	}
	return out
}

func join(a, b map[string]int64) map[string]int64 {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}
