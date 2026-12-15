package test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"opennamu/route"
	"opennamu/route/tool"
)

type memorySession struct {
	values     map[interface{}]interface{}
	read_count map[interface{}]int
}

func New_memory_session() *memorySession {
	return &memorySession{
		values:     map[interface{}]interface{}{},
		read_count: map[interface{}]int{},
	}
}

func (m *memorySession) ID() string { return "" }

func (m *memorySession) Get(key interface{}) interface{} {
	m.read_count[key]++
	value, ok := m.values[key]
	if !ok {
		return nil
	}
	return value
}

func (m *memorySession) Set(key, value interface{}) {
	m.values[key] = value
}

func (m *memorySession) Delete(key interface{}) {
	delete(m.values, key)
}

func (m *memorySession) Clear() {
	m.values = map[interface{}]interface{}{}
}

func (m *memorySession) AddFlash(value interface{}, vars ...string) {}

func (m *memorySession) Flashes(vars ...string) []interface{} { return nil }

func (m *memorySession) Options(o sessions.Options) {}

func (m *memorySession) Save() error { return nil }

func (m *memorySession) Get_read_count(key interface{}) int {
	return m.read_count[key]
}

func (m *memorySession) Recent_docs() []string {
	value, ok := m.values["lastest_document"].([]string)
	if !ok {
		return []string{}
	}
	return append([]string{}, value...)
}

func Test_view_w_add_recent_document(t *testing.T) {

	mk := func(initial []string) (tool.Config, *memorySession) {
		session := New_memory_session()
		if initial != nil {
			session.values["lastest_document"] = initial
		}
		return tool.Config{IP: "test_ip", Session: session}, session
	}

	check := func(name string, initial []string, doc string, want []string) {
		config, session := mk(initial)
		got := route.View_w_add_recent_document(config, doc)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
		stored := session.Recent_docs()
		if !reflect.DeepEqual(stored, want) {
			t.Errorf("%s: session stored %v, want %v", name, stored, want)
		}
	}

	check("empty add A", nil, "A", []string{"A"})

	check("nine add J", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I"},
		"J", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"})

	check("ten J revisit", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"},
		"J", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"})

	check("ten E revisit", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"},
		"E", []string{"A", "B", "C", "D", "F", "G", "H", "I", "J", "E"})

	check("ten A revisit", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"},
		"A", []string{"B", "C", "D", "E", "F", "G", "H", "I", "J", "A"})

	check("ten new K", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"},
		"K", []string{"B", "C", "D", "E", "F", "G", "H", "I", "J", "K"})

	check("two A revisit", []string{"A", "B"}, "A", []string{"B", "A"})
	check("single A revisit", []string{"A"}, "A", []string{"A"})

	check("empty doc name", []string{"A", "B", "C"}, "",
		[]string{"A", "B", "C"})

	nil_session_config := tool.Config{IP: "test_ip"}
	nil_session_got := route.View_w_add_recent_document(nil_session_config, "A")
	if !reflect.DeepEqual(nil_session_got, []string{}) {
		t.Errorf("nil session: got %v, want []", nil_session_got)
	}

	config, session := mk([]string{"A", "B", "C"})
	got := route.View_w_add_recent_document(config, "D")
	if !reflect.DeepEqual(got, session.Recent_docs()) {
		t.Errorf("session mismatch: got %v, session %v", got, session.Recent_docs())
	}
	if !reflect.DeepEqual(got, []string{"A", "B", "C", "D"}) {
		t.Errorf("representative case: got %v, want [A B C D]", got)
	}
}

func Test_View_w_normal_page_reads_recent_documents_once(t *testing.T) {
	db := Setup_rebuild_db(t)
	defer tool.DB_close(db)

	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/w/Example", nil)
	session := New_memory_session()
	config := tool.Config{IP: "admin_ip", Session: session}

	_, status := route.View_w(context, config, "Example", "")
	if status != http.StatusOK {
		t.Fatalf("View_w status=%d, want %d", status, http.StatusOK)
	}
	if reads := session.Get_read_count("lastest_document"); reads != 1 {
		t.Fatalf("recent-document reads=%d, want one read", reads)
	}
	if got := session.Recent_docs(); !reflect.DeepEqual(got, []string{"Example"}) {
		t.Fatalf("stored recent documents=%v, want [Example]", got)
	}
}

func Test_view_w_recent_documents(t *testing.T) {

	check := func(initial []string, want []string) {
		config := tool.Config{IP: "test_ip"}
		if initial != nil {
			session := New_memory_session()
			session.values["lastest_document"] = initial
			config.Session = session
		}
		got := route.View_w_recent_documents(config)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("View_w_recent_documents: got %v, want %v", got, want)
		}
	}

	check([]string{}, []string{})
	check(nil, []string{})
	check([]string{"A", "B"}, []string{"A", "B"})
}
