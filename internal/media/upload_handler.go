package media

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
)

type uploadHandler struct {
	media Module
}

type createUploadInput struct {
	Body struct {
		Kind        Kind    `json:"kind" enum:"avatar,banner,feed,chat,exam,dorm,group_avatar,student_id,campaign" doc:"What the file will be used for; group_avatar is a group conversation's photo, student_id a private photo of a student ID for verification, deleted once a moderator decides, campaign the picture of an admin's campaign"`
		ContentType string  `json:"contentType" enum:"image/jpeg,image/png,image/webp,image/gif,application/pdf,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/vnd.ms-excel,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.ms-powerpoint,application/vnd.openxmlformats-officedocument.presentationml.presentation,text/plain,text/markdown,application/zip" doc:"MIME type the file will be uploaded with; images for every kind, image/gif for avatar only, application/pdf also for exam, and every other type for chat only"`
		Size        int64   `json:"size" minimum:"1" doc:"Exact file size in bytes; 5 MiB max for avatars, group photos and campaigns, 2 MiB for a GIF avatar, 10 MiB for banners, feed, dorm, chat and exam images, 20 MiB for exam PDFs and chat files"`
		FileName    *string `json:"fileName,omitempty" maxLength:"1000" example:"Lecture 3 - Thermodynamics.pdf" doc:"Name shown to others and used for the download; required for chat files, 255 characters at most after cleaning"`
	}
}

type createUploadOutput struct {
	Body Upload
}

var createUploadOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "createMediaUpload",
	Method:        http.MethodPost,
	Path:          "/media/uploads",
	Summary:       "Start a media upload",
	Description:   "Creates a pending media item owned by the caller and returns a presigned URL to upload the file to. Avatars, banners, feed and dorm photos take images only; exam also takes PDFs; chat also takes PDF, Word, Excel, PowerPoint, text, Markdown and ZIP files, which need a fileName. A type the kind does not take, a file over its limit or a missing chat file name is a 400 invalid_upload.",
	Tags:          []string{"media"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest},
}))

func (h *uploadHandler) createUpload(ctx context.Context, in *createUploadInput) (*createUploadOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Error(http.StatusUnauthorized, "unauthorized", nil)
	}

	upload, err := h.media.CreateUpload(ctx, userID, in.Body.Kind, in.Body.ContentType, in.Body.Size, in.Body.FileName)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &createUploadOutput{Body: upload}, nil
}
