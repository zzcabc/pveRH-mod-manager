package modlib

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestModInfoWireFormat(t *testing.T) {
	// 两端共用模型后，用旧客户端认识的字段校验线上格式。
	const fields = `"game_ver":"3.7","author":"甲","mod_type":"植物MOD","name_cn":"花","name_en":"","file_name":"Flower.dll","url":"/main"`
	const files = `[{"path":"plugins/Flower.dll","url":"/main","size":4}]`
	for _, payload := range []string{"{" + fields + "}", "{" + fields + `,"files":` + files + "}"} {
		var info ModInfo
		if err := json.Unmarshal([]byte(payload), &info); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if json.Unmarshal(data, &got) != nil || json.Unmarshal([]byte(payload), &want) != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("清单字段变化 %s -> %s", payload, data)
		}
	}
	var empty ModInfo
	if err := json.Unmarshal([]byte(`{"files":[]}`), &empty); err != nil || empty.Files == nil {
		t.Fatalf("显式空清单不能按旧服务器单文件处理 %+v %v", empty, err)
	}
}
