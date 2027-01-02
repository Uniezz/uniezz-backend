// Package rewards owns Uniezz coins: the ledger of grants and spends, each student's balance and the rates, the daily quests and admin-made challenges that pay coins, and the shop that takes them. Other modules grant and spend coins, count actions, and join student_styles to show what a student wears.
package rewards

import (
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pruneQuestsEvery = 24 * time.Hour

type Module struct {
	tx         database.Transactor
	coins      *coinRepository
	quests     *questRepository
	challenges *challengeRepository
	rates      *rateRepository
	items      *itemRepository
	styles     *styleRepository
	reminder   Reminder
}

func New(pool *pgxpool.Pool, reminder Reminder, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:         db,
		coins:      newCoinRepository(db),
		quests:     newQuestRepository(db),
		challenges: newChallengeRepository(db),
		rates:      newRateRepository(db),
		items:      newItemRepository(db),
		styles:     newStyleRepository(db),
		reminder:   reminder,
	}
	if err := jobs.Register(runner, m.pruneQuests, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("rewards: %w", err)
	}
	if err := jobs.Schedule(runner, "rewards-prune-quests", PruneQuestsArgs{}, pruneQuestsEvery); err != nil {
		return Module{}, fmt.Errorf("rewards: %w", err)
	}
	for _, register := range []func() error{
		func() error {
			return jobs.Register(runner, m.remindQuests, jobs.Options{Timeout: time.Minute, MaxAttempts: 3})
		},
		func() error {
			return jobs.Register(runner, m.weeklyDigest, jobs.Options{Timeout: 5 * time.Minute, MaxAttempts: 3})
		},
		func() error { return jobs.Schedule(runner, "rewards-remind-quests", RemindQuestsArgs{}, remindEvery) },
		func() error { return jobs.Schedule(runner, "rewards-weekly-digest", WeeklyDigestArgs{}, remindEvery) },
	} {
		if err := register(); err != nil {
			return Module{}, fmt.Errorf("rewards: %w", err)
		}
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	quests := &questHandler{rewards: m}
	grants := &grantHandler{rewards: m}
	huma.Register(api, getMyDailyQuestsOperation, quests.getMyDailyQuests)
	huma.Register(api, listMyCoinGrantsOperation, grants.listMyCoinGrants)

	gifts := &giftHandler{rewards: m}
	huma.Register(api, giveCoinsOperation, gifts.giveCoins)

	challenges := &challengeHandler{rewards: m}
	huma.Register(api, listMyChallengesOperation, challenges.listMyChallenges)
	huma.Register(api, listChallengesOperation, challenges.listChallenges)
	huma.Register(api, createChallengeOperation, challenges.createChallenge)
	huma.Register(api, getChallengeOperation, challenges.getChallenge)
	huma.Register(api, updateChallengeOperation, challenges.updateChallenge)
	huma.Register(api, archiveChallengeOperation, challenges.archiveChallenge)

	rates := &rateHandler{rewards: m}
	huma.Register(api, listCoinRatesOperation, rates.listCoinRates)
	huma.Register(api, updateCoinRateOperation, rates.updateCoinRate)

	items := &itemHandler{rewards: m}
	huma.Register(api, listShopItemsOperation, items.listShopItems)
	huma.Register(api, createShopItemOperation, items.createShopItem)
	huma.Register(api, getShopItemOperation, items.getShopItem)
	huma.Register(api, replaceShopItemOperation, items.replaceShopItem)
	huma.Register(api, listMyShopItemsOperation, items.listMyShopItems)
	huma.Register(api, buyShopItemOperation, items.buyShopItem)

	styles := &styleHandler{rewards: m}
	huma.Register(api, setMyNameColorOperation, styles.setMyNameColor)
	huma.Register(api, removeMyNameColorOperation, styles.removeMyNameColor)
	huma.Register(api, setMyMessageColorOperation, styles.setMyMessageColor)
	huma.Register(api, removeMyMessageColorOperation, styles.removeMyMessageColor)
	huma.Register(api, wearShopItemOperation, styles.wearShopItem)
	huma.Register(api, takeOffShopItemOperation, styles.takeOffShopItem)

	spends := &spendHandler{rewards: m}
	huma.Register(api, listMyCoinSpendsOperation, spends.listMyCoinSpends)
}
