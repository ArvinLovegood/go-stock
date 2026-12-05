package notify

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildFeishuAtMarks(t *testing.T) {
	cases := []struct {
		name  string
		mode  string
		users string
		want  string
	}{
		{"缺省兼容-所有人", "", "", feishuAtAllMark},
		{"显式所有人", "all", "", feishuAtAllMark},
		{"不@", "none", "ou_ignored", ""},
		{"指定单个成员", "users", "ou_abc123", "<at id=ou_abc123></at>"},
		{"指定多个成员-逗号与换行", "users", "ou_a,ou_b\nou_c", "<at id=ou_a></at><at id=ou_b></at><at id=ou_c></at>"},
		{"指定成员-去重与尖括号", "users", "ou_a; ou_a；<ou_b>", "<at id=ou_a></at><at id=ou_b></at>"},
		{"users但没填id-不@", "users", "  ", ""},
		{"未知模式-回退所有人", "whatever", "ou_a", feishuAtAllMark},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, buildFeishuAtMarks(c.mode, c.users), c.name)
	}
}

func TestHasFeishuAtMark(t *testing.T) {
	assert.True(t, hasFeishuAtMark(`{"card":{"elements":[{"content":"<at id=all></at>\nhi"}]}}`))
	assert.True(t, hasFeishuAtMark(`<at id=ou_abc></at>`))
	assert.False(t, hasFeishuAtMark(`{"card":{"elements":[{"content":"普通消息"}]}}`))
}

func TestStripFeishuAtMarks(t *testing.T) {
	body := `{"content":"<at id=all></at><at id=ou_abc></at>\n财经速览"}`
	want := `{"content":"\n财经速览"}`
	assert.Equal(t, want, stripFeishuAtMarks(body))
	assert.Equal(t, "没有标记", stripFeishuAtMarks("没有标记"))
	assert.Equal(t, "<at id=all>截断", stripFeishuAtMarks("<at id=all>截断"))
}
