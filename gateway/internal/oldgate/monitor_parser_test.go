package oldgate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseMonitorHTML_ACM(t *testing.T) {
	const sample = `
<div id="monitor">
  <table class="data">
    <tr>
      <th class="first">Место</th>
      <th>Участник</th>
      <th class="prb">Задача A</th>
      <th class="prb">Задача B</th>
      <th class="total div">Задач</th>
      <th class="total">Штраф</th>
    </tr>
    <tr class="l">
      <td class="first">1</td>
      <td class="user"><a href="/users/?act=view&id=101">Иванов Иван</a></td>
      <td><b>+<br>12</b></td>
      <td><b>+1<br>45</b></td>
      <td class="total div">2</td>
      <td class="total">77</td>
    </tr>
    <tr>
      <td class="first">2</td>
      <td class="user"><a href="/users/?act=view&id=102">Петров Пётр</a></td>
      <td>-3</td>
      <td>.</td>
      <td class="total div">0</td>
      <td class="total">0</td>
    </tr>
    <tr class="stat"><th colspan="2" class="h">Статистика</th><th class="prb">A</th><th class="prb">B</th><th colspan="2"></th></tr>
    <tr class="stat l"><td class="h" colspan="2">Решивших</td><td>1</td><td>1</td><td colspan="2"></td></tr>
  </table>
</div>`

	rows, err := ParseMonitorHTML(strings.NewReader(sample), "acm")
	if err != nil {
		t.Fatalf("ParseMonitorHTML(acm) error = %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0].Place != 1 || rows[0].OldUserID != "101" || rows[0].UserName != "Иванов Иван" || rows[0].Solved != 2 || rows[0].Penalty != 77 {
		t.Fatalf("unexpected row[0]: %+v", rows[0])
	}
	if rows[1].Place != 2 || rows[1].OldUserID != "102" || rows[1].Solved != 0 || rows[1].Penalty != 0 {
		t.Fatalf("unexpected row[1]: %+v", rows[1])
	}
}

func TestParseMonitorHTML_Kirov(t *testing.T) {
	const sample = `
<div id="monitor">
  <table class="data">
    <tr><th class="first">Место</th><th>Участник</th><th class="prb" colspan="3">Задача A</th><th class="total div">Всего</th></tr>
    <tr class="l">
      <td class="first">1</td>
      <td class="user"><a href="/users/?id=101">Иванов Иван</a></td>
      <td class="l"><b>100</b></td><td class="m"><b>100</b></td><td class="r"><b>1</b></td>
      <td class="total div"><b>100</b></td>
    </tr>
    <tr class="stat"><th class="h" colspan="2">Статистика</th></tr>
  </table>
</div>`

	rows, err := ParseMonitorHTML(strings.NewReader(sample), "kirov")
	if err != nil {
		t.Fatalf("ParseMonitorHTML(kirov) error = %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if rows[0].OldUserID != "101" || rows[0].TotalScore != 100 {
		t.Fatalf("unexpected kirov row: %+v", rows[0])
	}
}

func TestParseSolutionsPageHTML(t *testing.T) {
	const sample = `
<table class="list" width="100%">
  <tr class="h"><th class="first">Время</th><th>Участник</th><th>Задача</th><th>Попытка</th><th>Результат</th><th>Балл</th><th class="last"></th></tr>
  <tr class="subactive">
    <td class="first">12:05</td>
    <td><a href="/users/?act=view&id=101">Иванов Иван</a></td>
    <td>A. <a href="?page=problems&act=view&id=10">Сумма</a></td>
    <td>2</td>
    <td>OK</td>
    <td>100</td>
    <td><a href="?action=view&id=777">view</a></td>
  </tr>
  <tr>
    <td class="first">12:06</td>
    <td><a href="/users/?act=view&id=102">Петров Пётр</a></td>
    <td>B. <a href="?page=problems&act=view&id=11">Графы</a></td>
    <td>1</td>
    <td>Тестируется...</td>
    <td>0</td>
    <td><a href="?action=view&id=778">view</a></td>
  </tr>
</table>`

	subs, _, err := ParseSolutionsPageHTML(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("ParseSolutionsPageHTML error = %v", err)
	}
	if len(subs) != 2 {
		t.Fatalf("got %d submissions, want 2", len(subs))
	}
	if subs[0].ID != "777" || subs[0].UserID != "101" || subs[0].ProblemID != "10" || !subs[0].IsFinished() || subs[0].Verdict != "OK" || subs[0].Points != 100 {
		t.Fatalf("unexpected sub[0]: %+v", subs[0])
	}
	if subs[1].ID != "778" || subs[1].UserID != "102" || subs[1].ProblemID != "11" || subs[1].IsFinished() {
		t.Fatalf("unexpected sub[1]: %+v", subs[1])
	}
}

func TestFetchSubmissions_MultiPagePagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("pageid")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if page == "" || page == "1" {
			_, _ = w.Write([]byte(`
<div class="pages"><a href="?page=status&pageid=1">1</a> <a href="?page=status&pageid=2">2</a></div>
<table class="list">
  <tr class="h"><th>Время</th><th>Участник</th><th>Задача</th><th>Попытка</th><th>Результат</th><th></th></tr>
  <tr><td>12:01</td><td><a href="?id=101">Иванов</a></td><td>A. <a href="?id=10">Сумма</a></td><td>1</td><td>OK</td><td><a href="?action=view&id=1">v</a></td></tr>
</table>`))
			return
		}
		_, _ = w.Write([]byte(`
<div class="pages"><a href="?page=status&pageid=1">1</a> <a href="?page=status&pageid=2">2</a></div>
<table class="list">
  <tr class="h"><th>Время</th><th>Участник</th><th>Задача</th><th>Попытка</th><th>Результат</th><th></th></tr>
  <tr><td>12:00</td><td><a href="?id=101">Иванов</a></td><td>A. <a href="?id=10">Сумма</a></td><td>1</td><td>WA</td><td><a href="?action=view&id=2">v</a></td></tr>
</table>`))
	}))
	defer srv.Close()

	client := NewClient(5*time.Second, AuthConfig{})
	subs, err := client.FetchSubmissions(context.Background(), srv.URL+"/?page=status")
	if err != nil {
		t.Fatalf("FetchSubmissions error = %v", err)
	}
	if len(subs) != 2 || subs[0].ID != "1" || subs[1].ID != "2" {
		t.Fatalf("expected 2 paginated submissions [1, 2], got %+v", subs)
	}
}

func TestAutoLoginAndRelogin(t *testing.T) {
	var logins int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login/" && r.Method == http.MethodPost {
			_ = r.ParseForm()
			if r.FormValue("login") == "judge" && r.FormValue("passwd") == "secret" {
				logins++
				http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "valid-sess", Path: "/"})
				http.Redirect(w, r, "/tester/", http.StatusFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<form><input name="login"><input name="passwd"></form>`))
			return
		}
		c, err := r.Cookie("PHPSESSID")
		if err != nil || c.Value != "valid-sess" {
			http.Redirect(w, r, "/login/", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`<table class="list"><tr class="h"><th>t</th><th>u</th><th>p</th><th>n</th><th>r</th></tr><tr><td>12:00</td><td><a href="?id=101">Иванов</a></td><td>A. <a href="?id=10">A+B</a></td><td>1</td><td>OK</td></tr></table>`))
	}))
	defer srv.Close()

	client := NewClient(5*time.Second, AuthConfig{
		BaseURL:   srv.URL,
		LoginPath: "/login/",
		Login:     "judge",
		Password:  "secret",
	})
	subs, err := client.FetchSubmissions(context.Background(), srv.URL+"/tester/?page=status")
	if err != nil {
		t.Fatalf("FetchSubmissions with auto-login failed: %v", err)
	}
	if len(subs) != 1 || subs[0].Verdict != "OK" || logins != 1 {
		t.Fatalf("unexpected result: subs=%+v logins=%d", subs, logins)
	}
}
