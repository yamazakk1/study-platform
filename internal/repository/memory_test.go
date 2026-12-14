package repository

import (
	"database/sql"
	"errors"
	"reflect"
	"study-platform/internal/domain"
	"testing"
)

func TestMemoryStudents(t *testing.T) {
	m := NewMemory()
	ctx := t.Context()
	for _, v := range []domain.Student{{Surname: "Z", Name: "B", StudyForm: domain.DayStudyForm}, {Surname: "A", Name: "C", StudyForm: domain.EveningStudyForm}, {Surname: "A", Name: "B", StudyForm: domain.DayStudyForm}} {
		if err := m.SaveStudent(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	list, err := m.Students(ctx)
	if err != nil || len(list) != 3 || list[0].ID != 3 || list[1].ID != 2 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	v := list[0]
	v.Name = "Updated"
	if err := m.SaveStudent(ctx, v); err != nil {
		t.Fatal(err)
	}
	got, err := m.Student(ctx, v.ID)
	if err != nil || got != v {
		t.Fatalf("got=%v err=%v", got, err)
	}
	list[0].Name = "external change"
	got, _ = m.Student(ctx, v.ID)
	if got != v {
		t.Fatal("list mutates storage")
	}
	for _, form := range []domain.StudyForm{domain.DayStudyForm, domain.EveningStudyForm, "unknown"} {
		want := int64(0)
		if form == domain.DayStudyForm {
			want = 2
		}
		if form == domain.EveningStudyForm {
			want = 1
		}
		n, err := m.CountStudents(ctx, form)
		if err != nil || n != want {
			t.Fatalf("count=%d err=%v", n, err)
		}
	}
	if _, err := m.Student(ctx, 99); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if err := m.SaveStudent(ctx, domain.Student{ID: 99}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
}

func TestMemorySubjectsAndCurricula(t *testing.T) {
	m := NewMemory()
	ctx := t.Context()
	for _, name := range []string{"Z", "A"} {
		if err := m.SaveSubject(ctx, domain.Subject{Name: name}); err != nil {
			t.Fatal(err)
		}
		if err := m.SaveCurriculum(ctx, domain.Curriculum{SpecialtyName: name}); err != nil {
			t.Fatal(err)
		}
	}
	subjects, _ := m.Subjects(ctx)
	curricula, _ := m.Curricula(ctx)
	if subjects[0].Name != "A" || curricula[0].SpecialtyName != "A" {
		t.Fatal(subjects, curricula)
	}
	if err := m.SaveSubject(ctx, domain.Subject{Name: "A"}); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	if err := m.SaveSubject(ctx, domain.Subject{ID: 1, Name: "A"}); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	subject := domain.Subject{ID: 1, Name: "Changed"}
	if err := m.SaveSubject(ctx, subject); err != nil {
		t.Fatal(err)
	}
	got, err := m.Subject(ctx, 1)
	if err != nil || got != subject {
		t.Fatal(got, err)
	}
	curriculum := domain.Curriculum{ID: 1, SpecialtyName: "Changed"}
	if err := m.SaveCurriculum(ctx, curriculum); err != nil {
		t.Fatal(err)
	}
	c, err := m.Curriculum(ctx, 1)
	if err != nil || c != curriculum {
		t.Fatal(c, err)
	}
	for _, err := range []error{m.SaveSubject(ctx, domain.Subject{ID: 99}), m.SaveCurriculum(ctx, domain.Curriculum{ID: 99})} {
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
	}
	if _, err := m.Subject(ctx, 99); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if _, err := m.Curriculum(ctx, 99); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
}

func TestMemoryPlanConstraintsAndLoad(t *testing.T) {
	m := NewMemory()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	item := domain.CurriculumSubject{CurriculumID: 1, SubjectID: 1, SemesterNumber: 2, HoursNeeded: 72, ControlForm: domain.ExamControlForm}
	if err := m.SavePlanItem(ctx, item, nil); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	must(m.SaveCurriculum(ctx, domain.Curriculum{SpecialtyName: "CS"}))
	if err := m.SavePlanItem(ctx, item, nil); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	must(m.SaveSubject(ctx, domain.Subject{Name: "Math"}))
	must(m.SavePlanItem(ctx, item, nil))
	if err := m.SavePlanItem(ctx, item, nil); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	changed := item
	changed.SemesterNumber = 1
	must(m.SavePlanItem(ctx, changed, &item))
	if _, err := m.PlanItem(ctx, 1, 1, 2); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if err := m.SavePlanItem(ctx, item, &item); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	must(m.SavePlanItem(ctx, item, nil))
	if err := m.SavePlanItem(ctx, item, &changed); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	got, err := m.PlanItem(ctx, 1, 1, 1)
	must(err)
	if got != changed {
		t.Fatal(got)
	}
	items, err := m.PlanItems(ctx)
	must(err)
	if !reflect.DeepEqual(items, []domain.CurriculumSubject{changed, item}) {
		t.Fatal(items)
	}
	loads, err := m.SubjectLoad(ctx, 1)
	must(err)
	if len(loads) != 2 || loads[0].Semester != 1 || loads[0].Specialty != "CS" || loads[0].Hours != 72 {
		t.Fatal(loads)
	}
	loads, err = m.SubjectLoad(ctx, 99)
	must(err)
	if len(loads) != 0 {
		t.Fatal(loads)
	}
}

func TestMemoryGrades(t *testing.T) {
	m := NewMemory()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := domain.Grade{StudentID: 1, SubjectID: 1, AcademicYear: 2025, SemesterNumber: 1, Value: domain.FiveGradeValue}
	if err := m.SaveGrade(ctx, g); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	must(m.SaveStudent(ctx, domain.Student{}))
	if err := m.SaveGrade(ctx, g); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	must(m.SaveSubject(ctx, domain.Subject{Name: "Math"}))
	must(m.SaveGrade(ctx, g))
	if err := m.SaveGrade(ctx, g); !errors.Is(err, ErrConstraint) {
		t.Fatal(err)
	}
	g.ID = 1
	g.Value = domain.FourGradeValue
	must(m.SaveGrade(ctx, g))
	got, err := m.Grade(ctx, 1)
	must(err)
	if got != g {
		t.Fatal(got)
	}
	g.ID = 0
	g.AcademicYear = 2026
	must(m.SaveGrade(ctx, g))
	grades, err := m.Grades(ctx)
	must(err)
	if len(grades) != 2 || grades[0].AcademicYear != 2026 {
		t.Fatal(grades)
	}
	if _, err := m.Grade(ctx, 99); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	g.ID = 99
	if err := m.SaveGrade(ctx, g); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
}
