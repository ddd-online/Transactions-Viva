package desktop

import "testing"

func TestStockSettingsMovedIntoTheSettingsPage(t *testing.T) {
	driver, model := open(t)
	if got := model.stock.Tabs(); len(got) != 5 {
		t.Fatalf("stock tabs = %v, want five", got)
	}
	// The 观察 group makes the page taller than the default window, which no
	// longer reaches the last 数据管理 row.
	if err := driver.Resize(1200, 1400); err != nil {
		t.Fatal(err)
	}
	click(t, driver, "设置")
	click(t, driver, "股票设置")
	if !shows(driver, "交易标签") || !shows(driver, "观察标签") || !shows(driver, "交易费用") ||
		!shows(driver, "最近操作") || !shows(driver, "归档到新账户") || !shows(driver, "重置股票数据") {
		t.Fatal("stock settings groups are missing")
	}
	if !shows(driver, "默认股票账户") || !shows(driver, "新增股票账户") {
		t.Fatal("stock account list is missing")
	}
	click(t, driver, "新增交易标签")
	driver.Type("低吸")
	click(t, driver, "添加标签")
	if !shows(driver, "低吸") {
		t.Fatal("added stock tag is not shown")
	}
	// 观察标签 is a second collection, and it starts empty. Both collections
	// label their button 添加标签; the second one on the page is the watch set's.
	click(t, driver, "新增观察标签")
	driver.Type("等突破")
	clickNthLabel(t, driver, "添加标签", 1)
	if !shows(driver, "等突破") {
		t.Fatal("added watch tag is not shown")
	}
	stockSettings, err := model.stock.StockSettings()
	if err != nil {
		t.Fatal(err)
	}
	foundTrade, foundWatch := false, false
	for _, tag := range stockSettings.TradeTags {
		if tag == "低吸" {
			foundTrade = true
		}
	}
	for _, tag := range stockSettings.WatchTags {
		if tag == "等突破" {
			foundWatch = true
		}
	}
	if !foundTrade {
		t.Fatalf("stock tag was not stored: %v", stockSettings.TradeTags)
	}
	if !foundWatch {
		t.Fatalf("watch tag was not stored: %v", stockSettings.WatchTags)
	}
}
