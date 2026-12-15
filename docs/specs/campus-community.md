---
visibility: internal
tags: [spec, community, chat, feed, profile, connections]
language: en
last_updated: 2026-12-05
---

# One campus community: chat, feed and people that work together

- **Owner:** Nikita Lysiuk (idea), PO (decision)
- **Status:** Draft. Written from the backend developer's interview. The PO marks each line ok or not ok before anything is built.

## Problem

A student's university life is spread across five or more platforms. Year groups talk in Telegram groups of 1,000 people. Friends write in Messenger. Notes from past years sit in a Discord server. People use Tinder or Dayvinchik to meet someone new, and Instagram to follow people. Every new intake builds this patchwork from scratch.

The communities that exist are invisible. A first-year student does not know that the dorm has a group chat, even though it would help. In a big group chat, a question asked today is buried tomorrow, several topics run in parallel and get mixed, and the same questions are asked again and again. Discord threads help for a moment but are also lost as the chat moves on. Discord channels are static, while the topics students discuss change every day.

Uniezz today repeats this split inside one app. The chat is a copy of Telegram and the feed is a copy of Instagram, and the two do not help each other:

- A student who finds an interesting profile, post comment or professor cannot send it to a friend in chat. They take a screenshot instead.
- Following a student gives almost nothing. The feed does not use it, and you cannot message the people you follow without a message request.
- Becoming a Connection is only possible through a random match in discovery. A student who knows their classmates' names finds them in the student list, follows them, and still cannot simply write to them. With 100 people in discovery, the one you are looking for may never appear.
- Students see two models of relationships (follow and Connection) and do not understand what each one gives.

Why people would leave the platforms they already use: not because Uniezz is a better Telegram or a better Instagram, but because the university community already exists in Uniezz the moment a student signs in. It is built around the university, it is easy to find, and its knowledge does not get lost.

## Solution

Uniezz is the place where your university community already exists the moment you sign in.

- **Before studies start**, a student finds their group mates by name and gets to know them.
- **When they want new people**, discovery introduces them to students they are likely to click with.
- **They follow the people who publish what matters to them**: the group representative, a student who does nails in the dorm, a barber, someone who sells things.
- **They find answers that other students left behind**, in posts and their comments.
- **Chat and feed stay independent.** Nothing lives inside the other. They complement each other: anything worth discussing in the feed can be sent to a chat as a live card, and people can be mentioned anywhere.

The idea has three parts:

1. **Two independent relationships with clear names and purposes** instead of follow and Connection.
2. **Everything worth sharing can be sent to a chat** as a live card.
3. **@mentions** in posts, comments and chat messages.

### Two relationships

| | **Mates** (working name) | **Subscription** (working name) |
|---|---|---|
| Meaning | Someone I know, or someone I want to get to know | Someone whose updates interest me |
| Consent | Both students agree | One-way, no consent needed |
| How it starts | A mate request from the profile that the other student accepts, **or** a mutual like in discovery. Both lead to the same relationship | One tap on the profile |
| What it gives | Write to each other directly without a message request, add each other to groups, appear at the top of the "send to" list | Their posts come first in my feed |
| Who sees it | **Only the student sees their own list of mates** | The subscriber count is public |

The two relationships do not depend on each other. Subscribing to each other does not make two students mates. Being mates does not subscribe them to each other.

Because the list of mates is private, a match in dating mode needs no special rule: nobody else can see who matched with whom.

Students who are neither mates nor subscribed can still write to each other through a message request, as today, limited by the recipient's "who can message me" setting.

The names are not final. "Mates" was chosen to avoid "friends", which students confuse with Instagram's follow. "Subscription" points to updates, like a channel, not to friendship.

## User stories

### Finding and relating to people

1. As a first-year student, I want to find my group mates in the student list by name, so that I can meet them before studies start.
2. As a student, I want to send a mate request from someone's profile, so that I can become mates with a person I already know without waiting for them to appear in discovery.
3. As a student who receives a mate request, I want to accept or decline it, so that only people I agree to become my mates.
4. As a student, I want a mutual like in discovery to make us mates, so that meeting someone new leads to the same relationship as meeting someone I know.
5. As a student, I want to see my list of mates, so that I can find the people I talk to.
6. As a student, I want my list of mates to be visible only to me, so that nobody learns whom I matched with in dating mode.
7. As a student, I want to write to my mates directly, so that I do not need a message request for people I already know.
8. As a student, I want to add my mates to a group chat, so that I can gather people I know in one place.
9. As a student, I want to stop being mates with someone, so that I can end the relationship when I no longer want it.
10. As a student, I want to subscribe to another student with one tap, so that I can follow their updates without asking.
11. As a student, I want the posts of the students I subscribe to to come first in my feed, so that I see what matters to me before everything else.
12. As a group representative, I want my classmates to subscribe to me, so that important information I publish reaches them.
13. As a student who offers services (nails, haircuts, selling things), I want people to subscribe to me, so that it is easier to reach my customers.
14. As a student, I want to see how many subscribers someone has, so that I can tell who is active and trusted.
15. As a student, I want to unsubscribe from someone, so that their posts stop being boosted in my feed.
16. As a student, I want to write to someone who is neither my mate nor my subscription through a message request, so that I can still reach anyone the recipient allows.
17. As a student, I want to see on a profile whether we are mates and whether I am subscribed, so that I know which buttons apply.

### Sharing to chat

18. As a student, I want to send a post comment to a chat, so that I can show a useful answer (for example "the professor confirmed the class is online") without retyping it.
19. As a student, I want to send a post comment to a friend just to discuss it, so that I do not need screenshots like in TikTok or Instagram.
20. As a student, I want to send a professor to a chat, so that I can recommend or warn about a professor.
21. As a student, I want to send a review of a professor or a comment on a course to a chat, so that I can point to the exact opinion I mean.
22. As a student, I want to send a student's profile to a chat. (Done in PR #152.)
23. As a student, I want to keep sending posts, courses and notes to a chat, as today.
24. As a student who receives a shared comment, I want to tap it and land on that comment inside its post, so that I see the full context.
25. As a student who receives a shared item that was deleted or that I may not see, I want the card to say it is unavailable, so that nothing hidden leaks to me.
26. As a student, I want to forward a shared card to another chat, so that I can pass it on.

### Mentions

27. As a student, I want to @mention another student in a post, a comment or a chat message, so that they notice it.
28. As a mentioned student, I want a notification that links to the place where I was mentioned, so that I can answer.
29. As a student, I want a mention to open the mentioned student's profile, so that I can see who they are.
30. As a student, I want mentions of students who blocked me, or whom I blocked, not to notify or reveal anyone, so that blocking keeps working.

### Landing page

31. As a visitor of the landing page, I want to see how many students already use Uniezz, so that I trust it. (Done in PR #152: `GET /profiles/count`.)

## Business rules

- Mates and subscriptions are independent. Neither creates, removes or requires the other.
- Becoming mates needs both students: an accepted mate request or a mutual like in discovery.
- The list of mates is visible only to its owner. Other students do not see it, or a count of it.
- The subscriber count is public. (Whether the list of subscribers is public is open, see Open questions.)
- Mates may write to each other without a message request and may add each other to groups.
- Everyone else writes through a message request, limited by the recipient's "who can message me" setting, as today.
- A block removes the mate relationship and both subscriptions, and hides each student from the other everywhere, as blocks do today.
- A shared card always shows the current state of the item for the person reading it: deleted or hidden items show as unavailable.
- **Day one:**
  - every existing Connection becomes a mate relationship;
  - every existing follow becomes a subscription;
  - a mutual follow does **not** become a mate relationship.

## Edge cases

- A student sends a mate request to someone who already sent them one: they become mates.
- A student sends a mate request again while one is pending: nothing changes.
- A mate request to a student who blocked them, or whom they blocked: it cannot be sent.
- The recipient of a mate request deletes their account or is banned: the request disappears.
- Two students stop being mates: their existing chat stays readable, and new messages follow the message request rules.
- A match in dating mode between an adult and a minor cannot happen today. Making mates through a request must keep the existing protection of minors.
- A shared comment whose post was deleted: the card is unavailable.
- A shared comment by a student the reader has blocked: the card is unavailable.
- Mentioning a student who does not exist or was deleted: the text stays, nobody is notified.
- Many mentions in one message: there must be a limit (number not decided).

## Affected places

Facts from the code as of 2026-12-05. The PO has not seen these. Developers confirm them.

- **Profile follows** (`profile_follows`, `/profiles/{id}/follow`, follower and following lists, `followersCount`, `followingCount`, `followedByMe`) become subscriptions. The public lists `/profiles/{id}/followers` and `/profiles/{id}/following` exist today.
- **Follow notification** (push event `follow`, listed in notifications as "followers") becomes a subscription notification.
- **Connections** (`connections` table, `/connections` list, `/connections/{id}`) become mates. The discovery deck and likes (`/connections/discover`, `/connections/candidates/{id}`) stay as one way to become mates.
- **Match notification** (push event `match`) and the chat system message `connected` would say the students became mates.
- **Who can message me** (`whoCanMessage`: `everyone`, `university`, `matches`): the value `matches` would mean mates.
- **Direct chat** (`POST /chat/conversations/direct`) is allowed today only between Connections. Others get `409 request_required`. Mates would replace Connections here.
- **Group members** today: a member may add their Connections and the students they follow who follow them back. Under this idea: mates only.
- **Feed order** today is newest first for everyone (`GET /feed/posts`). Subscriptions are not used.
- **Chat cards** today: post, course, notes, profile. To add: post comment, professor, professor review, course comment.
- **Report targets** already cover post, comment, user, file, course, message, course comment and professor review. Cards and reports name the same things.
- **Blocks** already remove follows in both directions (`RemoveFollowsBetween`) and hide Connections.
- **Mentions** do not exist anywhere yet: posts, comments, chat messages and notifications all need them.
- **Mobile and web apps**:
  - profile buttons (mate request, subscribe, message);
  - the "send to chat" sheet on posts, comments, professors, reviews and courses;
  - the mates list;
  - the new mate request screen.

## Success

- Students share content to chats with cards instead of screenshots: the number of card messages grows week over week.
- Students start conversations with people they found in the student list, not only through discovery matches.
- Subscriptions get used: the share of students with at least one subscription grows, and subscribed posts are opened more.

(Targets and numbers are for the PO to set.)

## Out of scope

- **Recommendation systems** for the feed and for discovery (embeddings of tags, nearest neighbours, models like Pinterest's). These are two separate future systems. They need data Uniezz does not have yet. Today the feed only puts subscribed authors first, and discovery keeps its current simple rules.
- **Detecting repeated questions in chats automatically.** It needs an AI reading chats over at least a week, which is too expensive now. Students already turn questions into posts by hand.
- **Posts inside group chats ("topics").** Feed and chat stay independent, and nothing lives inside the other.
- **Group invites through a card.** Joining a group is a permission, not a card.
- A share button that copies a link.

## Open questions

1. **Names.** Are "Mates" and "Subscription" the right names, in English, Polish and Ukrainian? Are there better ones?
2. **Open groups.** Should some groups be visible and joinable by students of the university (a dorm chat, a course chat), so that a new student can find them? Today every group is closed. This is the "I did not even know there was a dorm chat" problem.
3. **Feed.** Should subscribed posts come first in the main feed, or get a separate "Subscriptions" tab?
4. **Landing number.** Is the total enough, or should there also be a count per university?
5. **Subscriber list.** Should the list of a student's subscribers stay public, or only the count?
6. **Shareable things.** Comments on posts, professors, professor reviews and course comments are proposed. Should FAQ entries or anything else be shareable?
7. **Mention limit.** How many people may be mentioned in one post, comment or message?
