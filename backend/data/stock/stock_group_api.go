package stock

import (
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/db"
	"gorm.io/gorm"
)

// @Author spark
// @Date 2025/4/3 11:18
// @Desc
// -----------------------------------------------------------------------------------

type StockGroupApi struct {
	dao *gorm.DB
}

func NewStockGroupApi(dao *gorm.DB) *StockGroupApi {
	return &StockGroupApi{dao: db.Dao}
}

func (receiver StockGroupApi) AddGroup(group stockdata.Group) bool {
	// 检查是否已存在相同sort的组
	var existingGroup stockdata.Group
	err := receiver.dao.Where("sort = ?", group.Sort).First(&existingGroup).Error

	// 如果存在相同sort的组，则将该组及之后的所有组向后移动一位
	if err == nil {
		// 处理sort冲突：将相同sort值及之后的所有组向后移动一位
		receiver.dao.Model(&stockdata.Group{}).Where("sort >= ?", group.Sort).Update("sort", gorm.Expr("sort + ?", 1))
	}

	// 创建新组
	err = receiver.dao.Create(&group).Error
	return err == nil
}
func (receiver StockGroupApi) GetGroupList() []stockdata.Group {
	var groups []stockdata.Group
	receiver.dao.Order("sort ASC").Find(&groups)
	return groups
}
func (receiver StockGroupApi) UpdateGroupSort(id int, newSort int) bool {
	// First, get the current group to check if it exists
	var currentGroup stockdata.Group
	if err := receiver.dao.First(&currentGroup, id).Error; err != nil {
		return false
	}

	// If the new sort is the same as current, no need to update
	if currentGroup.Sort == newSort {
		return true
	}

	// Get all groups ordered by sort
	var allGroups []stockdata.Group
	receiver.dao.Order("sort ASC").Find(&allGroups)

	// Adjust sort numbers to make space for the new sort value
	if newSort > currentGroup.Sort {
		// Moving down: decrease sort of groups between old and new position
		receiver.dao.Model(&stockdata.Group{}).Where("sort > ? AND sort <= ? AND id != ?", currentGroup.Sort, newSort, id).Update("sort", gorm.Expr("sort - ?", 1))
	} else {
		// Moving up: increase sort of groups between new and old position
		receiver.dao.Model(&stockdata.Group{}).Where("sort >= ? AND sort < ? AND id != ?", newSort, currentGroup.Sort, id).Update("sort", gorm.Expr("sort + ?", 1))
	}

	// Update the target group's sort
	err := receiver.dao.Model(&stockdata.Group{}).Where("id = ?", id).Update("sort", newSort).Error
	return err == nil
}

// InitializeGroupSort initializes sort order for all groups based on created time
func (receiver StockGroupApi) InitializeGroupSort() bool {
	// Get all groups ordered by created time
	var groups []stockdata.Group
	err := receiver.dao.Order("created_at ASC").Find(&groups).Error
	if err != nil {
		return false
	}

	// Update each group with new sort value based on their position
	for i, group := range groups {
		newSort := i + 1
		err := receiver.dao.Model(&stockdata.Group{}).Where("id = ?", group.ID).Update("sort", newSort).Error
		if err != nil {
			return false
		}
	}
	return true
}
func (receiver StockGroupApi) GetGroupStockByGroupId(groupId int) []stockdata.GroupStock {
	var stockGroup []stockdata.GroupStock
	receiver.dao.Preload("GroupInfo").Where("group_id = ?", groupId).Find(&stockGroup)
	return stockGroup
}

// GetAllGroupStocks 一次返回全部分组-股票归属记录（预加载 GroupInfo）。
// 用于前端在「全部」标签页表格中渲染每只股票所属的分组，避免 N+1 查询。
func (receiver StockGroupApi) GetAllGroupStocks() []stockdata.GroupStock {
	var stockGroup []stockdata.GroupStock
	receiver.dao.Preload("GroupInfo").Find(&stockGroup)
	return stockGroup
}

func (receiver StockGroupApi) AddStockGroup(groupId int, stockCode string) bool {
	stockCode = stockcode.NormalizeStockCode(stockCode)
	err := receiver.dao.Where("group_id = ? and stock_code = ?", groupId, stockCode).FirstOrCreate(&stockdata.GroupStock{
		GroupId:   groupId,
		StockCode: stockCode,
	}).Updates(&stockdata.GroupStock{
		GroupId:   groupId,
		StockCode: stockCode,
	}).Error
	return err == nil
}

func (receiver StockGroupApi) RemoveStockGroup(code string, name string, id int) bool {
	code = stockcode.NormalizeStockCode(code)
	err := receiver.dao.Where("group_id = ? and stock_code = ?", id, code).Delete(&stockdata.GroupStock{}).Error
	return err == nil
}

func (receiver StockGroupApi) RemoveGroup(id int) bool {
	err := receiver.dao.Where("id = ?", id).Delete(&stockdata.Group{}).Error
	err = receiver.dao.Where("group_id = ?", id).Delete(&stockdata.GroupStock{}).Error
	return err == nil

}

// UpdateGroup 仅更新分组名称，sort 保持不变
func (receiver StockGroupApi) UpdateGroup(id int, name string) bool {
	if name == "" {
		return false
	}
	err := receiver.dao.Model(&stockdata.Group{}).Where("id = ?", id).Update("name", name).Error
	return err == nil
}
