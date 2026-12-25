package handlers

import (
	"context"
	"encoding/json/v2"
	"testing"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
)

func makeTagJSONContext(userID uuid.UUID, params param.Params, query string, body any) *app.RequestContext {
	c := makeAuthedContext(userID, params, query)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		c.Request.SetBody(raw)
		c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	}
	return c
}

func TestTags_CRUDDedupeOwnershipAndDeleteCleanup(t *testing.T) {
	db := setupTestDB(t)
	otherUser := uuid.New()

	// Create grouped tag
	createCtx := makeTagJSONContext(testUserID, nil, "", map[string]any{
		"name":      "美股核心",
		"groupName": "地区",
		"color":     "#4f46e5",
		"sortOrder": 1,
	})
	CreateTag(db)(context.Background(), createCtx)
	if createCtx.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createCtx.Response.StatusCode(), createCtx.Response.Body())
	}
	var created TagWithCount
	if err := json.Unmarshal(createCtx.Response.Body(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Color != "#4F46E5" || created.GroupName != "地区" || created.HoldingCount != 0 {
		t.Fatalf("unexpected created tag: %+v", created)
	}

	// Duplicate case-insensitive name in same group -> 409
	dupCtx := makeTagJSONContext(testUserID, nil, "", map[string]any{
		"name":      "美股核心",
		"groupName": "地区",
	})
	CreateTag(db)(context.Background(), dupCtx)
	if dupCtx.Response.StatusCode() != consts.StatusConflict {
		t.Fatalf("expected 409 duplicate tag, got %d: %s", dupCtx.Response.StatusCode(), dupCtx.Response.Body())
	}

	// Same name in different group -> allowed
	sameNameDiffGroupCtx := makeTagJSONContext(testUserID, nil, "", map[string]any{
		"name":      "美股核心",
		"groupName": "策略",
	})
	CreateTag(db)(context.Background(), sameNameDiffGroupCtx)
	if sameNameDiffGroupCtx.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201 for same name in different group, got %d: %s", sameNameDiffGroupCtx.Response.StatusCode(), sameNameDiffGroupCtx.Response.Body())
	}

	// Cross-user update/delete -> 404
	otherUpdate := makeTagJSONContext(otherUser, param.Params{{Key: "id", Value: created.ID.String()}}, "", map[string]any{"name": "劫持"})
	UpdateTag(db)(context.Background(), otherUpdate)
	if otherUpdate.Response.StatusCode() != consts.StatusNotFound {
		t.Fatalf("expected 404 cross-user update, got %d", otherUpdate.Response.StatusCode())
	}

	otherDelete := makeTagJSONContext(otherUser, param.Params{{Key: "id", Value: created.ID.String()}}, "", nil)
	DeleteTag(db)(context.Background(), otherDelete)
	if otherDelete.Response.StatusCode() != consts.StatusNotFound {
		t.Fatalf("expected 404 cross-user delete, got %d", otherDelete.Response.StatusCode())
	}

	// Seed a holding link and target, then verify ListTags count and DeleteTag cleanup
	holding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: uuid.New(),
		AssetId: models.AssetStocks, Symbol: "SPY.US", Name: "SPDR S&P 500", Currency: "USD",
		Value: decimal.NewFromInt(1000),
	}
	if err := db.Create(&holding).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.HoldingTag{HoldingID: holding.ID, TagID: created.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.PortfolioTagTarget{
		PortfolioID: testPortfolioID, TagID: created.ID, UserID: testUserID, TargetPct: decimal.NewFromInt(50),
	}).Error; err != nil {
		t.Fatal(err)
	}

	listCtx := makeAuthedContext(testUserID, nil, "")
	ListTags(db)(context.Background(), listCtx)
	if listCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 list tags, got %d: %s", listCtx.Response.StatusCode(), listCtx.Response.Body())
	}
	var listed []TagWithCount
	if err := json.Unmarshal(listCtx.Response.Body(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != created.ID || listed[0].HoldingCount != 1 {
		t.Fatalf("unexpected listed tags: %+v", listed)
	}

	// Update tag color and name
	updCtx := makeTagJSONContext(testUserID, param.Params{{Key: "id", Value: created.ID.String()}}, "", map[string]any{
		"name":  "美国宽基",
		"color": "#0ea5e9",
	})
	UpdateTag(db)(context.Background(), updCtx)
	if updCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 update tag, got %d: %s", updCtx.Response.StatusCode(), updCtx.Response.Body())
	}
	var updated TagWithCount
	if err := json.Unmarshal(updCtx.Response.Body(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Name != "美国宽基" || updated.Color != "#0EA5E9" || updated.HoldingCount != 1 {
		t.Fatalf("unexpected updated tag: %+v", updated)
	}

	// Delete tag removes links and targets
	delCtx := makeTagJSONContext(testUserID, param.Params{{Key: "id", Value: created.ID.String()}}, "", nil)
	DeleteTag(db)(context.Background(), delCtx)
	if delCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 delete tag, got %d: %s", delCtx.Response.StatusCode(), delCtx.Response.Body())
	}

	var htCount, ttCount int64
	db.Model(&models.HoldingTag{}).Where("tag_id = ?", created.ID).Count(&htCount)
	db.Model(&models.PortfolioTagTarget{}).Where("tag_id = ?", created.ID).Count(&ttCount)
	if htCount != 0 || ttCount != 0 {
		t.Fatalf("expected tag references cleaned up, got holding_tags=%d targets=%d", htCount, ttCount)
	}
}

func TestHoldingTags_ManualAPIMergeAndCreateWithTags(t *testing.T) {
	db := setupTestDB(t)
	otherUser := uuid.New()

	manualAcc := models.Account{ID: uuid.New(), UserID: testUserID, Name: "手工账户", ManagementType: models.AccountManagementManual, IsDefault: true}
	apiAcc := models.Account{ID: uuid.New(), UserID: testUserID, Name: "API账户", ManagementType: models.AccountManagementAPI}
	if err := db.Create(&[]models.Account{manualAcc, apiAcc}).Error; err != nil {
		t.Fatal(err)
	}

	tagA := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "科技", GroupName: "行业", Color: "#0EA5E9"}
	tagB := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "美股", GroupName: "地区", Color: "#4F46E5"}
	otherTag := models.Tag{ID: uuid.New(), UserID: otherUser, Name: "他人标签", GroupName: "地区", Color: "#EF4444"}
	if err := db.Create(&[]models.Tag{tagA, tagB, otherTag}).Error; err != nil {
		t.Fatal(err)
	}

	// CreateHolding with initial tagIds (register-only)
	createCtx := makeTagJSONContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "", map[string]any{
		"assetId":   models.AssetStocks,
		"symbol":    "AAPL.US",
		"name":      "Apple",
		"market":    "US",
		"currency":  "USD",
		"shares":    "0",
		"price":     "200",
		"value":     "0",
		"accountId": manualAcc.ID.String(),
		"tagIds":    []string{tagA.ID.String()},
	})
	CreateHolding(db)(context.Background(), createCtx)
	if createCtx.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201 CreateHolding with tagIds, got %d: %s", createCtx.Response.StatusCode(), createCtx.Response.Body())
	}
	var createdResp HoldingResponse
	if err := json.Unmarshal(createCtx.Response.Body(), &createdResp); err != nil {
		t.Fatal(err)
	}
	if len(createdResp.Tags) != 1 || createdResp.Tags[0].ID != tagA.ID {
		t.Fatalf("expected created holding to have tagA, got %+v", createdResp.Tags)
	}

	// Reject cross-user tag assignment
	badTagCtx := makeTagJSONContext(testUserID, param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "id", Value: createdResp.ID.String()},
	}, "", map[string]any{"tagIds": []string{otherTag.ID.String()}})
	SetHoldingTags(db)(context.Background(), badTagCtx)
	if badTagCtx.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for cross-user tagId, got %d: %s", badTagCtx.Response.StatusCode(), badTagCtx.Response.Body())
	}

	// API-managed holding for the same symbol in the same portfolio must ALSO allow SetHoldingTags
	apiHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAcc.ID,
		AssetId: models.AssetStocks, Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(2), Price: decimal.NewFromInt(200), Value: decimal.NewFromInt(400),
	}
	if err := db.Create(&apiHolding).Error; err != nil {
		t.Fatal(err)
	}

	apiTagCtx := makeTagJSONContext(testUserID, param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "id", Value: apiHolding.ID.String()},
	}, "", map[string]any{"tagIds": []string{tagB.ID.String()}})
	SetHoldingTags(db)(context.Background(), apiTagCtx)
	if apiTagCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 SetHoldingTags on API holding, got %d: %s", apiTagCtx.Response.StatusCode(), apiTagCtx.Response.Body())
	}

	// ListHoldings merge=true returns deduplicated union of tags from manual & API accounts
	listCtx := makeAuthedContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "merge=true")
	ListHoldings(db, emptyTestRouter)(context.Background(), listCtx)
	if listCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 ListHoldings merge, got %d: %s", listCtx.Response.StatusCode(), listCtx.Response.Body())
	}
	var merged []MergedHolding
	if err := json.Unmarshal(listCtx.Response.Body(), &merged); err != nil {
		t.Fatal(err)
	}
	if len(merged) != 1 || len(merged[0].Tags) != 2 {
		t.Fatalf("expected 1 merged holding with union of 2 tags, got %+v", merged)
	}
}

func TestPortfolioTagTargets_SaveGetAndValidate(t *testing.T) {
	db := setupTestDB(t)
	otherUser := uuid.New()

	tagA := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "美股", GroupName: "地区", Color: "#4F46E5"}
	tagB := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "A股", GroupName: "地区", Color: "#EF4444"}
	otherTag := models.Tag{ID: uuid.New(), UserID: otherUser, Name: "外人", GroupName: "地区", Color: "#10B981"}
	if err := db.Create(&[]models.Tag{tagA, tagB, otherTag}).Error; err != nil {
		t.Fatal(err)
	}

	// Save targets: tagA=60, tagB=0 (0 should be omitted/cleared)
	saveCtx := makeTagJSONContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "", map[string]any{
		"targets": []map[string]any{
			{"tagId": tagA.ID.String(), "targetPct": "60"},
			{"tagId": tagB.ID.String(), "targetPct": 0},
		},
	})
	SavePortfolioTagTargets(db)(context.Background(), saveCtx)
	if saveCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 save targets, got %d: %s", saveCtx.Response.StatusCode(), saveCtx.Response.Body())
	}

	getCtx := makeAuthedContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "")
	GetPortfolioTagTargets(db)(context.Background(), getCtx)
	if getCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 get targets, got %d", getCtx.Response.StatusCode())
	}
	var targets []models.PortfolioTagTarget
	if err := json.Unmarshal(getCtx.Response.Body(), &targets); err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].TagID != tagA.ID || !targets[0].TargetPct.Equal(decimal.NewFromInt(60)) {
		t.Fatalf("unexpected targets: %+v", targets)
	}

	// Invalid >100 and negative -> 400
	for _, badPct := range []any{-5, 105} {
		badCtx := makeTagJSONContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "", map[string]any{
			"targets": []map[string]any{{"tagId": tagA.ID.String(), "targetPct": badPct}},
		})
		SavePortfolioTagTargets(db)(context.Background(), badCtx)
		if badCtx.Response.StatusCode() != consts.StatusBadRequest {
			t.Fatalf("expected 400 for targetPct=%v, got %d", badPct, badCtx.Response.StatusCode())
		}
	}

	// Cross-user tag -> 400
	otherCtx := makeTagJSONContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "", map[string]any{
		"targets": []map[string]any{{"tagId": otherTag.ID.String(), "targetPct": 30}},
	})
	SavePortfolioTagTargets(db)(context.Background(), otherCtx)
	if otherCtx.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for cross-user tag target, got %d", otherCtx.Response.StatusCode())
	}
}

func TestGetSummary_WithTagsMultiTagAndFXCache(t *testing.T) {
	db := setupTestDB(t)
	fx := &countingFXSource{rate: decimal.NewFromInt(7)}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"sina": fx})
	defer router.Close()

	p2ID := uuid.New()
	if err := db.Create(&models.Portfolio{ID: p2ID, UserID: testUserID, Name: "第二组合"}).Error; err != nil {
		t.Fatal(err)
	}

	tagUS := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "美股", GroupName: "地区", Color: "#4F46E5"}
	tagTech := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "科技", GroupName: "行业", Color: "#0EA5E9"}
	if err := db.Create(&[]models.Tag{tagUS, tagTech}).Error; err != nil {
		t.Fatal(err)
	}

	// h1: 100 USD (700 CNY), cost 50 USD (350 CNY), tagged with both 美股 and 科技
	h1 := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: models.AssetStocks, Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
		Value: decimal.NewFromInt(100), Cost: decimal.NewFromInt(50),
	}
	// h2: 300 CNY, cost 300 CNY, untagged
	h2 := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: p2ID,
		AssetId: models.AssetBonds, Symbol: "511010.SH", Name: "国债ETF", Currency: "CNY",
		Value: decimal.NewFromInt(300), Cost: decimal.NewFromInt(300),
	}
	if err := db.Create(&[]models.Holding{h1, h2}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]models.HoldingTag{
		{HoldingID: h1.ID, TagID: tagUS.ID},
		{HoldingID: h1.ID, TagID: tagTech.ID},
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := makeAuthedContext(testUserID, nil, "currency=CNY")
	GetSummary(db, router)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var resp SummaryResponse
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if fx.calls.Load() != 1 {
		t.Fatalf("expected 1 cached FX call, got %d", fx.calls.Load())
	}
	if !resp.HoldingsTotal.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("expected holdingsTotal 1000, got %s", resp.HoldingsTotal)
	}
	if len(resp.Tags) != 2 {
		t.Fatalf("expected 2 tags in summary, got %+v", resp.Tags)
	}
	if !resp.Tags[0].Value.Equal(decimal.NewFromInt(700)) || !resp.Tags[0].Profit.Equal(decimal.NewFromInt(350)) || resp.Tags[0].HoldingCount != 1 {
		t.Fatalf("unexpected tag summary[0]: %+v", resp.Tags[0])
	}
	if resp.Untagged == nil || !resp.Untagged.Value.Equal(decimal.NewFromInt(300)) || resp.Untagged.HoldingCount != 1 {
		t.Fatalf("unexpected untagged summary: %+v", resp.Untagged)
	}
	if gu, ok := resp.GroupUntagged["地区"]; !ok || !gu.Value.Equal(decimal.NewFromInt(300)) {
		t.Fatalf("unexpected groupUntagged[地区]: %+v", resp.GroupUntagged)
	}
}

func TestTagHoldingCount_ExcludesHiddenHoldings(t *testing.T) {
	db := setupTestDB(t)

	tag := models.Tag{ID: uuid.New(), UserID: testUserID, Name: "科技", GroupName: "行业", Color: "#4F46E5"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatal(err)
	}

	visibleHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: models.AssetStocks, Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
		Value: decimal.NewFromInt(100), Cost: decimal.NewFromInt(80), Hidden: false,
	}
	hiddenHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: models.AssetStocks, Symbol: "MSFT.US", Name: "Microsoft", Currency: "USD",
		Value: decimal.NewFromInt(200), Cost: decimal.NewFromInt(150), Hidden: true,
	}
	if err := db.Create(&[]models.Holding{visibleHolding, hiddenHolding}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]models.HoldingTag{
		{HoldingID: visibleHolding.ID, TagID: tag.ID},
		{HoldingID: hiddenHolding.ID, TagID: tag.ID},
	}).Error; err != nil {
		t.Fatal(err)
	}

	listCtx := makeAuthedContext(testUserID, nil, "")
	ListTags(db)(context.Background(), listCtx)
	if listCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("ListTags status=%d: %s", listCtx.Response.StatusCode(), listCtx.Response.Body())
	}
	var listed []TagWithCount
	if err := json.Unmarshal(listCtx.Response.Body(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].HoldingCount != 1 {
		t.Fatalf("expected ListTags holdingCount=1 (excluding hidden), got %+v", listed)
	}

	updCtx := makeTagJSONContext(testUserID, param.Params{{Key: "id", Value: tag.ID.String()}}, "", map[string]any{
		"name": "硬科技",
	})
	UpdateTag(db)(context.Background(), updCtx)
	if updCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("UpdateTag status=%d: %s", updCtx.Response.StatusCode(), updCtx.Response.Body())
	}
	var updated TagWithCount
	if err := json.Unmarshal(updCtx.Response.Body(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.HoldingCount != 1 {
		t.Fatalf("expected UpdateTag holdingCount=1 (excluding hidden), got %d", updated.HoldingCount)
	}
}
