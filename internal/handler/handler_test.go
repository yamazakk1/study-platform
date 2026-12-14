package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"study-platform/internal/repository"
	"study-platform/internal/service"
)

func TestCreateAndEditForms(t *testing.T) {
	t.Chdir("../..")
	h, err := New(service.New(repository.NewMemory()))
	if err != nil {
		t.Fatal(err)
	}
	routes := h.Routes()

	for _, tt := range []struct {
		path string
		form url.Values
	}{
		{"/students/form", url.Values{"surname": {"Иванов"}, "name": {"Иван"}, "entry_year": {"2026"}, "study_form": {"DAY"}, "group": {"101"}}},
		{"/curricula/form", url.Values{"specialty_name": {"Информатика"}}},
		{"/subjects/form", url.Values{"name": {"Алгебра"}}},
		{"/grades/form", url.Values{"academic_year": {"2026"}, "semester_number": {"1"}, "student_id": {"1"}, "subject_id": {"1"}, "value": {"5"}}},
	} {
		t.Run(tt.path, func(t *testing.T) {
			create := httptest.NewRecorder()
			routes.ServeHTTP(create, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if create.Code != http.StatusOK || strings.Contains(create.Body.String(), `name="id"`) {
				t.Fatalf("create form must not send an ID, status %d", create.Code)
			}

			save := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			routes.ServeHTTP(save, req)
			if save.Code != http.StatusSeeOther {
				t.Fatalf("create returned %d: %s", save.Code, save.Body.String())
			}

			edit := httptest.NewRecorder()
			routes.ServeHTTP(edit, httptest.NewRequest(http.MethodGet, tt.path+"?id=1", nil))
			if edit.Code != http.StatusOK || !strings.Contains(edit.Body.String(), `name="id" value="1"`) {
				t.Fatalf("edit form must send the saved ID, status %d", edit.Code)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	(&Handler{}).Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || response.Body.String() != "ok\n" {
		t.Fatalf("health check returned %d %q", response.Code, response.Body.String())
	}
}

func TestIntegrationSubjectValidationAndPersistence(t *testing.T) {
	t.Chdir("../..")
	store := repository.NewMemory()
	h, err := New(service.New(store))
	if err != nil {
		t.Fatal(err)
	}
	routes := h.Routes()
	for _, tc := range []struct {
		name   string
		status int
	}{{"   ", 400}, {" Math ", 303}, {"Math", 400}} {
		req := httptest.NewRequest(http.MethodPost, "/subjects/form", strings.NewReader(url.Values{"name": {tc.name}, "description": {"Linear algebra"}, "short_name": {"LA"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		routes.ServeHTTP(res, req)
		if res.Code != tc.status {
			t.Fatalf("name=%q: status=%d body=%s", tc.name, res.Code, res.Body.String())
		}
		if tc.status == 303 && res.Header().Get("Location") != "/" {
			t.Fatal("missing redirect")
		}
	}
	subjects, err := store.Subjects(t.Context())
	if err != nil || len(subjects) != 1 || subjects[0].Name != "Math" || subjects[0].Description != "Linear algebra" || subjects[0].ShortName != "LA" {
		t.Fatalf("subjects=%v err=%v", subjects, err)
	}
	for _, path := range []string{"/students/form", "/curricula/form", "/subjects/form", "/grades/form"} {
		for _, tc := range []struct {
			query  string
			status int
		}{{"?id=bad", 400}, {"?id=999", 404}} {
			res := httptest.NewRecorder()
			routes.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path+tc.query, nil))
			if res.Code != tc.status {
				t.Fatalf("%s%s: %d", path, tc.query, res.Code)
			}
		}
	}
}

func TestID(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		want    int64
		invalid bool
	}{{"", 0, false}, {"1", 1, false}, {"-1", 0, true}, {"0", 0, true}, {"abc", 0, true}, {"9223372036854775808", 0, true}} {
		got, err := id(tc.raw)
		if got != tc.want || (err != nil) != tc.invalid {
			t.Errorf("id(%q)=%d,%v", tc.raw, got, err)
		}
	}
}

func TestIntegrationPlanLifecycle(t *testing.T) {
	t.Chdir("../..")
	store := repository.NewMemory()
	h, err := New(service.New(store))
	if err != nil {
		t.Fatal(err)
	}
	routes := h.Routes()
	request := func(method, path string, form url.Values, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		routes.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	request("POST", "/curricula/form", url.Values{"specialty_name": {"CS"}}, 303)
	request("POST", "/subjects/form", url.Values{"name": {"Math"}}, 303)
	request("GET", "/plan/form", nil, 200)
	form := url.Values{"curriculum_id": {"1"}, "subject_id": {"1"}, "semester_number": {"1"}, "hours_needed": {"72"}, "control_form": {"EXAM"}}
	request("POST", "/plan/form", form, 303)
	request("POST", "/plan/form", form, 400)
	request("GET", "/plan/form?curriculum=1&subject=1&semester=1", nil, 200)
	form.Set("original_curriculum", "1")
	form.Set("original_subject", "1")
	form.Set("original_semester", "1")
	form.Set("semester_number", "2")
	request("POST", "/plan/form", form, 303)
	item, err := store.PlanItem(t.Context(), 1, 1, 2)
	if err != nil || item.HoursNeeded != 72 {
		t.Fatal(item, err)
	}
	for _, path := range []string{"/", "/?form=DAY&subject=1", "/?form=bad", "/?subject=bad"} {
		body := request("GET", path, nil, 200)
		if !strings.Contains(body, "Math") {
			t.Fatal("missing saved subject")
		}
	}
	request("GET", "/plan/form?curriculum=bad&subject=1&semester=1", nil, 400)
	request("GET", "/plan/form?curriculum=1&subject=1&semester=9", nil, 404)
	form.Set("original_curriculum", "bad")
	request("POST", "/plan/form", form, 400)
}

func TestInvalidFormSubmissions(t *testing.T) {
	t.Chdir("../..")
	h, err := New(service.New(repository.NewMemory()))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/students/form", "/curricula/form", "/subjects/form", "/grades/form", "/plan/form"} {
		for _, form := range []url.Values{{}, {"id": {"bad"}, "curriculum_id": {"bad"}}} {
			req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			res := httptest.NewRecorder()
			h.Routes().ServeHTTP(res, req)
			if res.Code != 400 {
				t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
			}
		}
	}
}
