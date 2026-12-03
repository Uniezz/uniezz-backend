package push

import (
	"regexp"
	"unicode/utf8"
)

const (
	maxPreviewLength = 150
	defaultLanguage  = "pl"
	photoPreview     = "📷"
	fallbackTitle    = "Uniezz"
	eventOthers      = Event("others")
)

var tokenPattern = regexp.MustCompile(`^Expo(nent)?PushToken\[[A-Za-z0-9_-]{1,190}\]$`)

var phrases = map[Event]map[string]string{
	EventModeration: {
		"pl": "Moderacja podjęła decyzję dotyczącą Twojego konta. Szczegóły są w e-mailu.",
		"en": "A moderation decision was taken about your account. Check your email for details.",
		"uk": "Модерація ухвалила рішення щодо вашого акаунта. Подробиці в електронному листі.",
		"ru": "Модерация приняла решение по вашему аккаунту. Подробности в письме.",
		"be": "Мадэрацыя прыняла рашэнне наконт вашага акаўнта. Падрабязнасці ў лісце.",
		"de": "Die Moderation hat eine Entscheidung zu deinem Konto getroffen. Details stehen in der E-Mail.",
		"es": "La moderación ha tomado una decisión sobre tu cuenta. Revisa tu correo para ver los detalles.",
	},
	EventMatch: {
		"pl": "Macie dopasowanie! Przywitaj się.",
		"en": "It's a match! Say hi.",
		"uk": "У вас метч! Привітайся.",
		"ru": "У вас мэтч! Поздоровайся.",
		"be": "У вас метч! Прывітайся.",
		"de": "Es ist ein Match! Sag Hallo.",
		"es": "¡Es un match! Saluda.",
	},
	EventReaction: {
		"pl": "Reakcja %s na „%s”",
		"en": "Reacted %s to “%s”",
		"uk": "Реакція %s на «%s»",
		"ru": "Реакция %s на «%s»",
		"be": "Рэакцыя %s на «%s»",
		"de": "Reaktion %s auf „%s“",
		"es": "Reacción %s a «%s»",
	},
	EventGroupAdded: {
		"pl": "%s dodaje Cię do grupy",
		"en": "%s added you to the group",
		"uk": "%s: вас додано до групи",
		"ru": "%s: вас добавили в группу",
		"be": "%s: вас дадалі ў групу",
		"de": "%s hat dich zur Gruppe hinzugefügt",
		"es": "%s te añadió al grupo",
	},
	EventComment: {
		"pl": "Komentarz do Twojego posta",
		"en": "Commented on your post",
		"uk": "Коментар до вашого допису",
		"ru": "Комментарий к вашему посту",
		"be": "Каментарый да вашага допісу",
		"de": "Kommentar zu deinem Beitrag",
		"es": "Comentario en tu publicación",
	},
	EventReply: {
		"pl": "Odpowiedź na Twój komentarz",
		"en": "Replied to your comment",
		"uk": "Відповідь на ваш коментар",
		"ru": "Ответ на ваш комментарий",
		"be": "Адказ на ваш каментарый",
		"de": "Antwort auf deinen Kommentar",
		"es": "Respuesta a tu comentario",
	},
	EventCourseComment: {
		"pl": "Komentarz do Twojego kursu",
		"en": "Commented on your course",
		"uk": "Коментар до вашого курсу",
		"ru": "Комментарий к вашему курсу",
		"be": "Каментарый да вашага курса",
		"de": "Kommentar zu deinem Kurs",
		"es": "Comentario en tu curso",
	},
	EventFollow: {
		"pl": "Obserwuje Cię teraz",
		"en": "Started following you",
		"uk": "Новий підписник",
		"ru": "Новый подписчик",
		"be": "Новы падпісчык",
		"de": "Folgt dir jetzt",
		"es": "Ahora te sigue",
	},
	EventPostLike: {
		"pl": "Polubienie Twojego posta",
		"en": "Liked your post",
		"uk": "Подобається ваш допис",
		"ru": "Нравится ваш пост",
		"be": "Падабаецца ваш допіс",
		"de": "Gefällt dein Beitrag",
		"es": "Me gusta en tu publicación",
	},
	EventCommentLike: {
		"pl": "Polubienie Twojego komentarza",
		"en": "Liked your comment",
		"uk": "Подобається ваш коментар",
		"ru": "Нравится ваш комментарий",
		"be": "Падабаецца ваш каментарый",
		"de": "Gefällt dein Kommentar",
		"es": "Me gusta en tu comentario",
	},
	EventReferral: {
		"pl": "Dołącza do Uniezz z Twojego zaproszenia",
		"en": "Joined Uniezz with your invite",
		"uk": "Тепер в Uniezz за вашим запрошенням",
		"ru": "Теперь в Uniezz по вашему приглашению",
		"be": "Цяпер у Uniezz па вашым запрашэнні",
		"de": "Ist Uniezz über deine Einladung beigetreten",
		"es": "Se unió a Uniezz con tu invitación",
	},
	eventOthers: {
		"pl": "%s i jeszcze %d",
		"en": "%s and %d others",
		"uk": "%s і ще %d",
		"ru": "%s и ещё %d",
		"be": "%s і яшчэ %d",
		"de": "%s und %d weitere",
		"es": "%s y %d más",
	},
}

func cleanToken(token string) (string, error) {
	if !tokenPattern.MatchString(token) {
		return "", ErrInvalidInput
	}
	return token, nil
}

func shortPreview(text string) string {
	if utf8.RuneCountInString(text) <= maxPreviewLength {
		return text
	}
	return string([]rune(text)[:maxPreviewLength-1]) + "…"
}

func phrase(event Event, language string) string {
	if p, ok := phrases[event][language]; ok {
		return p
	}
	return phrases[event][defaultLanguage]
}
