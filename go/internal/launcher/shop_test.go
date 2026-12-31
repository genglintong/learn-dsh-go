package launcher

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dsh-lesson/internal/profile"
)

func TestShopPrice(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "profiles", "shop")
	if err := createProfile(dir, "shop", []string{}); err != nil {
		t.Fatal(err)
	}
	copyInput := func(file, kind string) {
		t.Helper()
		data, e := os.ReadFile(filepath.Join("..", "..", "..", "examples", "launcher-"+kind+".patch.yml"))
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(file, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	same, sale := filepath.Join(home, "same.yml"), filepath.Join(home, "sale.yml")
	copyInput(filepath.Join(dir, profile.PatchFile), "shop")
	copyInput(filepath.Join(home, profile.PatchFile), "home")
	copyInput(same, "home")
	copyInput(sale, "sale")
	boot := func(Start) int { t.Fatal("导出不应该启动应用"); return 1 }
	for _, tc := range []struct {
		name    string
		files   []string
		want    float64
		changed bool
	}{
		{"固定两层", nil, 9, false}, {"同值再促销", []string{same, sale}, 12, false}, {"促销再改回", []string{sale, same}, 9, true},
	} {
		var out, err bytes.Buffer
		args := []string{"shop", string(Dump)}
		for _, file := range tc.files {
			args = append(args, "--patch", file)
		}
		if code := Execute(args, home, &out, &err, boot); code != 0 || err.Len() != 0 {
			t.Fatal("检查失败")
		}
		entries, e := profile.LayerRows(out.Bytes())
		if e != nil || len(entries) != 2 || entries[1]["id"] != "admin" {
			t.Fatal("输出树的结构被改动")
		}
		items, ok := rowList(entries[0]["config"])
		if !ok || len(items) != 1 || items[0]["id"] != "price" {
			t.Fatal("需要一条价格记录")
		}
		price, ok := items[0]["config"].(Row)
		if !ok || price["unit"] != tc.want || len(price) != 1 {
			t.Error("整个 config 应当被最后一层替换")
		}
		first, _, _ := strings.Cut(out.String(), "\n")
		if strings.Contains(first, same) != tc.changed || strings.Count(out.String(), "# == ") != 2 {
			t.Error("等值覆盖不应被标为改写者")
		}
		t.Logf("%s，单价 %.0f，同值文件是否改变过价格 %t", tc.name, tc.want, tc.changed)
	}
	var out, diag bytes.Buffer
	bad := []string{"shop", string(Dump), "--patch", sale, "--patch", filepath.Join(home, "absent.yml")}
	if code := Execute(bad, home, &out, &diag, boot); code != 1 || out.Len() != 0 || diag.Len() == 0 {
		t.Fatal("末层失效不能输出前几层的价格")
	}
	out.Reset()
	diag.Reset()
	code := Execute([]string{"shop", string(Schema)}, home, &out, &diag, boot)
	var doc struct {
		Cordis struct {
			Complete bool
			Entries  []struct{ Path, Status string }
		} `json:"x-cordis"`
	}
	if code != 1 || json.Unmarshal(out.Bytes(), &doc) != nil || doc.Cordis.Complete || len(doc.Cordis.Entries) != 3 {
		t.Fatal("未知插件仍需交付部分文档")
	}
	if row := doc.Cordis.Entries[1]; row.Path != "/0/config/0" || row.Status != "error" || doc.Cordis.Entries[2].Status != "schema" {
		t.Fatal("未知报价插件必须定位到子项且不能妨碍管理插件")
	}
	t.Log("报价插件未知，管理插件仍有定义，退出 1")
}
