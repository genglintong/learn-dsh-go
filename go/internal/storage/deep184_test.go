package storage

import (
	"testing"
)

func TestDeep184Rules(t *testing.T) {
	s := basket()
	if s.validate() != nil {
		t.Fatal("应能打开商品表")
	}
	s.Name = "../basket"
	if s.validate() == nil {
		t.Fatal("域名不能当相对路径用")
	}
	s = basket()
	s.Tables["Price"] = nil
	if s.validate() == nil {
		t.Fatal("拒绝大写表名")
	}
	s = split()
	s.CompatibleVersions = []int{1, 2}
	if s.validate() == nil {
		t.Fatal("不能把当前版本再登记为旧版本")
	}
	s = basket()
	s.Global.Validate = func(Value) bool { return true }
	if s.validate() == nil {
		t.Fatal("全局槽必须能够区分未写入")
	}
}
