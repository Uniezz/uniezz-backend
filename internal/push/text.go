package push

import (
	"regexp"
	"time"
	"unicode/utf8"
)

const (
	maxPreviewLength = 150
	defaultLanguage  = "pl"
	photoPreview     = "📷"
	fallbackTitle    = "uniezz"
	eventOthers      = Event("others")
)

var tokenPattern = regexp.MustCompile(`^Expo(nent)?PushToken\[[A-Za-z0-9_-]{1,190}\]$`)

var phrases = map[Event]map[string]string{
	EventLikesWaiting: {
		"pl": "Osoby, którym się podobasz: %d. Zajrzyj do Poznaj i odpowiedz.",
		"en": "People who like you: %d. Open Meet to answer.",
		"uk": "Люди, яким ви подобаєтеся: %d. Зазирніть у Знайомства й відповідайте.",
		"ru": "Люди, которым вы нравитесь: %d. Загляните в Знакомства и ответьте.",
		"be": "Людзі, якім вы падабаецеся: %d. Зазірніце ў Знаёмствы і адкажыце.",
		"de": "Personen, denen du gefällst: %d. Öffne Leute und antworte.",
		"es": "Personas a las que les gustas: %d. Abre Conocer y responde.",
	},
	EventQuestsWaiting: {
		"pl": "Dzisiejsze zadania wciąż czekają. Zrób je i zgarnij monety.",
		"en": "Today's quests are still waiting. Finish them to earn coins.",
		"uk": "Сьогоднішні завдання ще чекають. Виконайте їх і отримайте монети.",
		"ru": "Сегодняшние задания всё ещё ждут. Выполните их и получите монеты.",
		"be": "Сённяшнія заданні яшчэ чакаюць. Выканайце іх і атрымайце манеты.",
		"de": "Die Aufgaben von heute warten noch. Erledige sie und sammle Münzen.",
		"es": "Las misiones de hoy siguen esperando. Complétalas y gana monedas.",
	},
	EventWeeklyDigest: {
		"pl": "Twój tydzień w uniezz: polubienia %d · monety +%d",
		"en": "Your week on uniezz: likes %d · coins +%d",
		"uk": "Ваш тиждень в uniezz: вподобання %d · монети +%d",
		"ru": "Ваша неделя в uniezz: лайки %d · монеты +%d",
		"be": "Ваш тыдзень у uniezz: лайкі %d · манеты +%d",
		"de": "Deine Woche bei uniezz: Likes %d · Münzen +%d",
		"es": "Tu semana en uniezz: me gusta %d · monedas +%d",
	},
	EventPostMilestone: {
		"pl": "Twój post ma już %d polubień",
		"en": "Your post has %d likes",
		"uk": "Ваш допис має вже %d вподобань",
		"ru": "У вашего поста уже %d лайков",
		"be": "У вашага допісу ўжо %d лайкаў",
		"de": "Dein Beitrag hat schon %d Likes",
		"es": "Tu publicación ya tiene %d me gusta",
	},
	EventVerificationApproved: {
		"pl": "Twój status studenta jest potwierdzony. Możesz już publikować i pisać do innych.",
		"en": "Your student status is verified. You can now post and message others.",
		"uk": "Ваш статус студента підтверджено. Тепер ви можете публікувати та писати іншим.",
		"ru": "Ваш статус студента подтверждён. Теперь вы можете публиковать и писать другим.",
		"be": "Ваш статус студэнта пацверджаны. Цяпер вы можаце публікаваць і пісаць іншым.",
		"de": "Dein Studierendenstatus ist bestätigt. Du kannst jetzt posten und anderen schreiben.",
		"es": "Tu condición de estudiante está verificada. Ya puedes publicar y escribir a otros.",
	},
	EventVerificationDeclined: {
		"pl": "Nie udało się potwierdzić Twojego statusu studenta. Sprawdź powód w aplikacji i spróbuj ponownie.",
		"en": "We could not verify your student status. See why in the app and try again.",
		"uk": "Не вдалося підтвердити ваш статус студента. Перегляньте причину в застосунку та спробуйте ще раз.",
		"ru": "Не удалось подтвердить ваш статус студента. Посмотрите причину в приложении и попробуйте снова.",
		"be": "Не ўдалося пацвердзіць ваш статус студэнта. Паглядзіце прычыну ў праграме і паспрабуйце зноў.",
		"de": "Wir konnten deinen Studierendenstatus nicht bestätigen. Sieh dir den Grund in der App an und versuche es erneut.",
		"es": "No pudimos verificar tu condición de estudiante. Consulta el motivo en la app e inténtalo de nuevo.",
	},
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
	EventRequest: {
		"pl": "%s chce Cię poznać",
		"en": "%s wants to get to know you",
		"uk": "%s хоче з тобою познайомитися",
		"ru": "%s хочет с тобой познакомиться",
		"be": "%s хоча з табой пазнаёміцца",
		"de": "%s möchte dich kennenlernen",
		"es": "%s quiere conocerte",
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
		"pl": "Dołącza do uniezz z Twojego zaproszenia",
		"en": "Joined uniezz with your invite",
		"uk": "Тепер в uniezz за вашим запрошенням",
		"ru": "Теперь в uniezz по вашему приглашению",
		"be": "Цяпер у uniezz па вашым запрашэнні",
		"de": "Ist uniezz über deine Einladung beigetreten",
		"es": "Se unió a uniezz con tu invitación",
	},
	EventGift: {
		"pl": "Masz prezent",
		"en": "Sent you a gift",
		"uk": "Подарунок для вас",
		"ru": "Подарок для вас",
		"be": "Падарунак для вас",
		"de": "Hat dir ein Geschenk gemacht",
		"es": "Te envió un regalo",
	},
	EventCoinGift: {
		"pl": "Masz prezent od uniezz: monety +%d",
		"en": "A gift for you from uniezz: coins +%d",
		"uk": "Подарунок для вас від uniezz: монети +%d",
		"ru": "Подарок для вас от uniezz: монеты +%d",
		"be": "Падарунак для вас ад uniezz: манеты +%d",
		"de": "Ein Geschenk für dich von uniezz: Münzen +%d",
		"es": "Un regalo para ti de uniezz: monedas +%d",
	},
	EventSuperLike: {
		"pl": "Superlike dla Ciebie",
		"en": "Super liked you",
		"uk": "Суперлайк для вас",
		"ru": "Суперлайк для вас",
		"be": "Суперлайк для вас",
		"de": "Hat dir ein Superlike gegeben",
		"es": "Te dio un superlike",
	},
	EventNudge: {
		"pl": "Studenci z Twojej uczelni już są w uniezz. Zobacz, kto.",
		"en": "Students from your university are already on uniezz. See who.",
		"uk": "Студенти з вашого університету вже в uniezz. Подивіться, хто.",
		"ru": "Студенты вашего университета уже в uniezz. Посмотрите, кто.",
		"be": "Студэнты вашага ўніверсітэта ўжо ў uniezz. Паглядзіце, хто.",
		"de": "Studierende deiner Uni sind schon bei uniezz. Sieh nach, wer.",
		"es": "Ya hay estudiantes de tu universidad en uniezz. Mira quién.",
	},
	EventMeetupRequest: {
		"pl": "Prosi o dołączenie do planu",
		"en": "Asks to join your plan",
		"uk": "Просить долучитися до плану",
		"ru": "Просит присоединиться к плану",
		"be": "Просіць далучыцца да плана",
		"de": "Möchte bei deinem Plan dabei sein",
		"es": "Pide unirse a tu plan",
	},
	EventMeetupRequestsWaiting: {
		"pl": "Prośby czekające na odpowiedź: %d. Plan zaczyna się już niedługo.",
		"en": "Requests waiting for your answer: %d. The plan starts soon.",
		"uk": "Запити чекають на відповідь: %d. План починається вже скоро.",
		"ru": "Запросы ждут ответа: %d. План начинается уже скоро.",
		"be": "Запыты чакаюць адказу: %d. План пачынаецца ўжо хутка.",
		"de": "Anfragen, die auf deine Antwort warten: %d. Der Plan beginnt bald.",
		"es": "Solicitudes que esperan tu respuesta: %d. El plan empieza pronto.",
	},
	EventMeetupAccepted: {
		"pl": "Masz miejsce! Zobacz dokładny adres i czat.",
		"en": "You're in! See the exact place and the chat.",
		"uk": "Місце ваше! Перегляньте точну адресу й чат.",
		"ru": "Место ваше! Посмотрите точный адрес и чат.",
		"be": "Месца ваша! Паглядзіце дакладны адрас і чат.",
		"de": "Du bist dabei! Sieh dir den genauen Ort und den Chat an.",
		"es": "¡Tienes plaza! Mira la dirección exacta y el chat.",
	},
	EventMeetupLeft: {
		"pl": "Rezygnuje z planu",
		"en": "Is no longer joining your plan",
		"uk": "Не долучиться до плану",
		"ru": "Не присоединится к плану",
		"be": "Не далучыцца да плана",
		"de": "Ist bei deinem Plan nicht mehr dabei",
		"es": "Ya no se une a tu plan",
	},
	EventMeetupRemoved: {
		"pl": "Nie masz już miejsca w tym planie.",
		"en": "You no longer have a place in this plan.",
		"uk": "У вас більше немає місця в цьому плані.",
		"ru": "У вас больше нет места в этом плане.",
		"be": "У вас больш няма месца ў гэтым плане.",
		"de": "Du hast keinen Platz mehr bei diesem Plan.",
		"es": "Ya no tienes plaza en este plan.",
	},
	EventMeetupCanceled: {
		"pl": "Plan odwołany.",
		"en": "The plan was canceled.",
		"uk": "План скасовано.",
		"ru": "План отменён.",
		"be": "План адменены.",
		"de": "Der Plan wurde abgesagt.",
		"es": "El plan se ha cancelado.",
	},
	EventMeetupNew: {
		"pl": "Ma nowy plan",
		"en": "Has a new plan",
		"uk": "Має новий план",
		"ru": "Делится новым планом",
		"be": "Мае новы план",
		"de": "Hat einen neuen Plan",
		"es": "Tiene un nuevo plan",
	},
	EventMeetupsNearby: {
		"pl": "Nowe plany w Twoim mieście: %d. Zobacz je na mapie.",
		"en": "New plans in your city: %d. See them on the map.",
		"uk": "Нові плани у вашому місті: %d. Перегляньте їх на мапі.",
		"ru": "Новые планы в вашем городе: %d. Посмотрите их на карте.",
		"be": "Новыя планы ў вашым горадзе: %d. Паглядзіце іх на мапе.",
		"de": "Neue Pläne in deiner Stadt: %d. Sieh sie dir auf der Karte an.",
		"es": "Planes nuevos en tu ciudad: %d. Míralos en el mapa.",
	},
	EventProfessorReview: {
		"pl": "Jest nowa opinia. Zobacz, co piszą inni.",
		"en": "There is a new review. See what others say.",
		"uk": "Є новий відгук. Подивіться, що пишуть інші.",
		"ru": "Есть новый отзыв. Посмотрите, что пишут другие.",
		"be": "Ёсць новы водгук. Паглядзіце, што пішуць іншыя.",
		"de": "Es gibt eine neue Bewertung. Sieh nach, was andere schreiben.",
		"es": "Hay una opinión nueva. Mira qué dicen los demás.",
	},
	EventDormReview: {
		"pl": "Jest nowa opinia. Zobacz, co piszą inni.",
		"en": "There is a new review. See what others say.",
		"uk": "Є новий відгук. Подивіться, що пишуть інші.",
		"ru": "Есть новый отзыв. Посмотрите, что пишут другие.",
		"be": "Ёсць новы водгук. Паглядзіце, што пішуць іншыя.",
		"de": "Es gibt eine neue Bewertung. Sieh nach, was andere schreiben.",
		"es": "Hay una opinión nueva. Mira qué dicen los demás.",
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

// otherWordings take turns with the event's phrase, so a push that may come every day does not read the same.
var otherWordings = map[Event]map[string][]string{
	EventLikesWaiting: {
		"pl": {
			"Ktoś nowy Cię polubił. Czekają na odpowiedź: %d.",
			"Polubienia bez odpowiedzi: %d. Zajrzyj do Poznaj.",
			"Teraz Twój ruch. Polubienia dla Ciebie: %d.",
		},
		"en": {
			"Someone new likes you. Waiting for your answer: %d.",
			"Likes without an answer: %d. Open Meet.",
			"Your move. Likes for you: %d.",
		},
		"uk": {
			"Ви сподобалися комусь новому. Чекають на відповідь: %d.",
			"Вподобання без відповіді: %d. Зазирніть у Знайомства.",
			"Тепер ваш хід. Вподобання для вас: %d.",
		},
		"ru": {
			"Вы понравились кому-то новому. Ждут ответа: %d.",
			"Лайки без ответа: %d. Загляните в Знакомства.",
			"Теперь ваш ход. Лайки для вас: %d.",
		},
		"be": {
			"Вы спадабаліся камусьці новаму. Чакаюць адказу: %d.",
			"Лайкі без адказу: %d. Зазірніце ў Знаёмствы.",
			"Цяпер ваш ход. Лайкі для вас: %d.",
		},
		"de": {
			"Du gefällst jemand Neuem. Warten auf deine Antwort: %d.",
			"Likes ohne Antwort: %d. Öffne Leute.",
			"Du bist dran. Likes für dich: %d.",
		},
		"es": {
			"Le gustas a alguien nuevo. Esperan tu respuesta: %d.",
			"Me gusta sin responder: %d. Abre Conocer.",
			"Te toca. Me gusta para ti: %d.",
		},
	},
	EventQuestsWaiting: {
		"pl": {
			"Został jeszcze wieczór na dzisiejsze zadania.",
			"Zrób choć jedno zadanie i zgarnij dziś monety.",
			"Dziś jeszcze żadne zadanie nie jest zrobione. Zacznij od jednego.",
		},
		"en": {
			"There is still an evening left for today's quests.",
			"Finish just one quest and earn coins today.",
			"No quests done today yet. Start with one.",
		},
		"uk": {
			"На сьогоднішні завдання ще є цілий вечір.",
			"Виконайте хоча б одне завдання й отримайте монети сьогодні.",
			"Сьогодні ще жодного виконаного завдання. Почніть з одного.",
		},
		"ru": {
			"На сегодняшние задания ещё есть целый вечер.",
			"Выполните хотя бы одно задание и получите монеты сегодня.",
			"Сегодня ещё ни одного выполненного задания. Начните с одного.",
		},
		"be": {
			"На сённяшнія заданні яшчэ ёсць цэлы вечар.",
			"Выканайце хаця б адно заданне і атрымайце манеты сёння.",
			"Сёння яшчэ ніводнага выкананага задання. Пачніце з аднаго.",
		},
		"de": {
			"Für die Aufgaben von heute bleibt noch der ganze Abend.",
			"Erledige nur eine Aufgabe und sammle heute Münzen.",
			"Heute ist noch keine Aufgabe erledigt. Fang mit einer an.",
		},
		"es": {
			"Aún queda la noche para las misiones de hoy.",
			"Completa solo una misión y gana monedas hoy.",
			"Hoy aún no has completado ninguna misión. Empieza por una.",
		},
	},
	EventMeetupsNearby: {
		"pl": {
			"Coś się dzieje w Twoim mieście. Nowe plany: %d.",
			"Szukasz towarzystwa? Nowe plany w Twoim mieście: %d.",
			"Nowe plany na mapie: %d. Może któryś dla Ciebie?",
		},
		"en": {
			"Something is going on in your city. New plans: %d.",
			"Looking for company? New plans in your city: %d.",
			"New plans on the map: %d. Maybe one is for you?",
		},
		"uk": {
			"У вашому місті щось відбувається. Нові плани: %d.",
			"Шукаєте компанію? Нові плани у вашому місті: %d.",
			"Нові плани на мапі: %d. Може, якийсь для вас?",
		},
		"ru": {
			"В вашем городе что-то происходит. Новые планы: %d.",
			"Ищете компанию? Новые планы в вашем городе: %d.",
			"Новые планы на карте: %d. Может, какой-то для вас?",
		},
		"be": {
			"У вашым горадзе нешта адбываецца. Новыя планы: %d.",
			"Шукаеце кампанію? Новыя планы ў вашым горадзе: %d.",
			"Новыя планы на карце: %d. Можа, нейкі для вас?",
		},
		"de": {
			"In deiner Stadt ist etwas los. Neue Pläne: %d.",
			"Suchst du Gesellschaft? Neue Pläne in deiner Stadt: %d.",
			"Neue Pläne auf der Karte: %d. Vielleicht ist einer für dich?",
		},
		"es": {
			"Algo pasa en tu ciudad. Planes nuevos: %d.",
			"¿Buscas compañía? Planes nuevos en tu ciudad: %d.",
			"Planes nuevos en el mapa: %d. ¿Quizá uno para ti?",
		},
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

// wordingOfDay changes the wording every day, so two days in a row never read the same.
func wordingOfDay(event Event, language string, now time.Time) string {
	others, ok := otherWordings[event][language]
	if !ok {
		others = otherWordings[event][defaultLanguage]
	}
	n := int(now.Unix()/int64(24*60*60)) % (len(others) + 1)
	if n == 0 {
		return phrase(event, language)
	}
	return others[n-1]
}
