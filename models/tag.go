package models

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	DefaultTagColor = "#4F46E5"
	MaxTagNameLen   = 50
	MaxTagGroupLen  = 50
)

// Tag defines a user-scoped custom classification tag with an optional group dimension (e.g., 地区/行业/策略).
type Tag struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;comment:标签唯一ID" json:"id"`
	UserID    uuid.UUID `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	Name      string    `gorm:"size:50;not null;comment:标签名称" json:"name"`
	GroupName string    `gorm:"size:50;not null;default:'';comment:分组维度名称" json:"groupName"`
	Color     string    `gorm:"size:20;not null;default:'#4F46E5';comment:展示颜色(#RRGGBB)" json:"color"`
	SortOrder int       `gorm:"not null;default:0;comment:排序权重" json:"sortOrder"`
	CreatedAt time.Time `gorm:"autoCreateTime;timestamptz;comment:创建时间" json:"createdAt"`
}

func (Tag) TableName() string { return "tags" }

// HoldingTag links a holding to a user tag.
type HoldingTag struct {
	HoldingID uuid.UUID `gorm:"type:uuid;primaryKey;comment:持仓ID" json:"holdingId"`
	TagID     uuid.UUID `gorm:"type:uuid;primaryKey;index;comment:标签ID" json:"tagId"`
	CreatedAt time.Time `gorm:"autoCreateTime;timestamptz;comment:绑定时间" json:"createdAt"`
}

func (HoldingTag) TableName() string { return "holding_tags" }

// PortfolioTagTarget stores an optional target allocation percentage (0-100) for a tag inside a portfolio.
type PortfolioTagTarget struct {
	PortfolioID uuid.UUID       `gorm:"type:uuid;primaryKey;comment:组合ID" json:"portfolioId"`
	TagID       uuid.UUID       `gorm:"type:uuid;primaryKey;index;comment:标签ID" json:"tagId"`
	UserID      uuid.UUID       `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	TargetPct   decimal.Decimal `gorm:"type:decimal;not null;default:0;comment:目标占比(0-100)" json:"targetPct"`
	UpdatedAt   time.Time       `gorm:"autoUpdateTime;timestamptz;comment:更新时间" json:"updatedAt"`
}

func (PortfolioTagTarget) TableName() string { return "portfolio_tag_targets" }

// ValidateTagName trims and validates a tag name.
func ValidateTagName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New("标签名称不能为空")
	}
	if utf8.RuneCountInString(trimmed) > MaxTagNameLen {
		return "", fmt.Errorf("标签名称不能超过 %d 个字符", MaxTagNameLen)
	}
	return trimmed, nil
}

// ValidateTagGroupName trims and validates an optional tag group dimension name.
func ValidateTagGroupName(group string) (string, error) {
	trimmed := strings.TrimSpace(group)
	if utf8.RuneCountInString(trimmed) > MaxTagGroupLen {
		return "", fmt.Errorf("分组名称不能超过 %d 个字符", MaxTagGroupLen)
	}
	return trimmed, nil
}

// NormalizeTagColor trims and validates a #RRGGBB hex color, returning uppercase or DefaultTagColor when empty.
func NormalizeTagColor(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultTagColor, nil
	}
	if len(trimmed) != 7 || trimmed[0] != '#' {
		return "", errors.New("颜色格式无效，请使用 #RRGGBB")
	}
	for i := 1; i < 7; i++ {
		ch := trimmed[i]
		isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
		if !isHex {
			return "", errors.New("颜色格式无效，请使用 #RRGGBB")
		}
	}
	return strings.ToUpper(trimmed), nil
}

// FormatTagCSVLabel formats a tag for CSV export ("分组:名称" or "名称").
func FormatTagCSVLabel(t Tag) string {
	if t.GroupName != "" {
		return t.GroupName + ":" + t.Name
	}
	return t.Name
}

// SortTags sorts tags deterministically: non-empty groups ascending first, ungrouped last,
// then by SortOrder ASC, Name ASC, and ID ASC.
func SortTags(tags []Tag) {
	slices.SortFunc(tags, func(a, b Tag) int {
		aEmpty := a.GroupName == ""
		bEmpty := b.GroupName == ""
		if aEmpty != bEmpty {
			if aEmpty {
				return 1
			}
			return -1
		}
		return cmp.Or(
			cmp.Compare(a.GroupName, b.GroupName),
			cmp.Compare(a.SortOrder, b.SortOrder),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.ID.String(), b.ID.String()),
		)
	})
}

// LoadTagsByHoldingIDs loads tags grouped by holding ID via a single JOIN query.
func LoadTagsByHoldingIDs(db *gorm.DB, holdingIDs []uuid.UUID) (map[uuid.UUID][]Tag, error) {
	result := make(map[uuid.UUID][]Tag, len(holdingIDs))
	if len(holdingIDs) == 0 {
		return result, nil
	}
	type row struct {
		HoldingID uuid.UUID `gorm:"column:holding_id"`
		ID        uuid.UUID `gorm:"column:id"`
		UserID    uuid.UUID `gorm:"column:user_id"`
		Name      string    `gorm:"column:name"`
		GroupName string    `gorm:"column:group_name"`
		Color     string    `gorm:"column:color"`
		SortOrder int       `gorm:"column:sort_order"`
		CreatedAt time.Time `gorm:"column:created_at"`
	}
	var rows []row
	if err := db.Table("holding_tags ht").
		Select("ht.holding_id, t.id, t.user_id, t.name, t.group_name, t.color, t.sort_order, t.created_at").
		Joins("INNER JOIN tags t ON t.id = ht.tag_id").
		Where("ht.holding_id IN ?", holdingIDs).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		result[r.HoldingID] = append(result[r.HoldingID], Tag{
			ID:        r.ID,
			UserID:    r.UserID,
			Name:      r.Name,
			GroupName: r.GroupName,
			Color:     r.Color,
			SortOrder: r.SortOrder,
			CreatedAt: r.CreatedAt,
		})
	}
	for hid := range result {
		SortTags(result[hid])
	}
	return result, nil
}

// ReplaceHoldingTags atomically replaces a holding's tags after verifying ownership of every tag ID.
func ReplaceHoldingTags(tx *gorm.DB, userID, holdingID uuid.UUID, tagIDs []uuid.UUID) ([]Tag, error) {
	uniqueIDs := make([]uuid.UUID, 0, len(tagIDs))
	seen := make(map[uuid.UUID]bool, len(tagIDs))
	for _, id := range tagIDs {
		if id == uuid.Nil() {
			return nil, errors.New("标签ID无效")
		}
		if !seen[id] {
			seen[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}

	var resolved []Tag
	if len(uniqueIDs) > 0 {
		if err := tx.Where("user_id = ? AND id IN ?", userID, uniqueIDs).Find(&resolved).Error; err != nil {
			return nil, err
		}
		if len(resolved) != len(uniqueIDs) {
			return nil, errors.New("包含不存在或无权限的标签")
		}
		SortTags(resolved)
	} else {
		resolved = []Tag{}
	}

	if err := tx.Where("holding_id = ?", holdingID).Delete(&HoldingTag{}).Error; err != nil {
		return nil, err
	}
	if len(uniqueIDs) > 0 {
		links := make([]HoldingTag, len(uniqueIDs))
		for i, tid := range uniqueIDs {
			links[i] = HoldingTag{
				HoldingID: holdingID,
				TagID:     tid,
			}
		}
		if err := tx.Create(&links).Error; err != nil {
			return nil, err
		}
	}
	return resolved, nil
}

// DeleteHoldingTagsByHoldingID deletes all tag links for a single holding.
func DeleteHoldingTagsByHoldingID(tx *gorm.DB, holdingID uuid.UUID) error {
	return tx.Where("holding_id = ?", holdingID).Delete(&HoldingTag{}).Error
}

// DeleteHoldingTagsByHoldingIDs deletes all tag links for multiple holdings.
func DeleteHoldingTagsByHoldingIDs(tx *gorm.DB, holdingIDs []uuid.UUID) error {
	if len(holdingIDs) == 0 {
		return nil
	}
	return tx.Where("holding_id IN ?", holdingIDs).Delete(&HoldingTag{}).Error
}

// MergeHoldingTags moves tag associations from srcHoldingID onto dstHoldingID, ignoring duplicates.
func MergeHoldingTags(tx *gorm.DB, srcHoldingID, dstHoldingID uuid.UUID) error {
	var srcLinks []HoldingTag
	if err := tx.Where("holding_id = ?", srcHoldingID).Find(&srcLinks).Error; err != nil {
		return err
	}
	if len(srcLinks) == 0 {
		return nil
	}
	dstLinks := make([]HoldingTag, len(srcLinks))
	for i, l := range srcLinks {
		dstLinks[i] = HoldingTag{
			HoldingID: dstHoldingID,
			TagID:     l.TagID,
		}
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&dstLinks).Error; err != nil {
		return err
	}
	return tx.Where("holding_id = ?", srcHoldingID).Delete(&HoldingTag{}).Error
}
