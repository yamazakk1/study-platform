package service

import (
	"context"
	"errors"
	"study-platform/internal/domain"
	"study-platform/internal/repository"
	"testing"
)

type subjectStore struct {
	Store
	got   domain.Subject
	err   error
	calls int
}

func (s *subjectStore) SaveSubject(_ context.Context, v domain.Subject) error {
	s.got = v
	s.calls++
	return s.err
}
func TestSaveSubject(t *testing.T) {
	for _, name := range []string{"", "   ", " Math "} {
		t.Run(name, func(t *testing.T) {
			failure := errors.New("store failed")
			store := &subjectStore{err: failure}
			err := New(store).SaveSubject(context.Background(), domain.Subject{Name: name})
			if name != " Math " {
				if !errors.Is(err, ErrInvalid) || store.calls != 0 {
					t.Fatalf("invalid input: err=%v calls=%d", err, store.calls)
				}
				return
			}
			if !errors.Is(err, failure) || store.got.Name != "Math" || store.calls != 1 {
				t.Fatalf("got %+v, %v", store, err)
			}
		})
	}
}
func TestValidation(t *testing.T) {
	s := New(nil)
	ctx := context.Background()
	for name, run := range map[string]func() error{
		"student":    func() error { return s.SaveStudent(ctx, domain.Student{}) },
		"curriculum": func() error { return s.SaveCurriculum(ctx, domain.Curriculum{}) },
		"plan":       func() error { return s.SavePlanItem(ctx, domain.CurriculumSubject{}, nil) },
		"grade":      func() error { return s.SaveGrade(ctx, domain.Grade{}) },
		"count":      func() error { _, err := s.CountStudents(ctx, "bad"); return err },
		"load":       func() error { _, err := s.SubjectLoad(ctx, 0); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if !errors.Is(run(), ErrInvalid) {
				t.Fatal("expected validation error")
			}
		})
	}
	for _, form := range []domain.StudyForm{domain.DayStudyForm, domain.EveningStudyForm, domain.CorrespondenceStudyForm} {
		if !ValidStudyForm(form) {
			t.Fatal(form)
		}
	}
}
func TestIntegrationMemory(t *testing.T) {
	ctx := context.Background()
	s := New(repository.NewMemory())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SaveStudent(ctx, domain.Student{Surname: " Smith ", Name: " Ann ", Group: " A ", EntryYear: 2026, StudyForm: domain.DayStudyForm}))
	student, err := s.Student(ctx, 1)
	must(err)
	if student.Surname != "Smith" || student.Group != "A" {
		t.Fatal(student)
	}
	must(s.SaveCurriculum(ctx, domain.Curriculum{SpecialtyName: " CS "}))
	must(s.SaveSubject(ctx, domain.Subject{Name: " Math "}))
	item := domain.CurriculumSubject{CurriculumID: 1, SubjectID: 1, SemesterNumber: 1, HoursNeeded: 72, ControlForm: domain.ExamControlForm}
	must(s.SavePlanItem(ctx, item, nil))
	if err := s.SavePlanItem(ctx, item, nil); !errors.Is(err, repository.ErrConstraint) {
		t.Fatal(err)
	}
	changed := item
	changed.SemesterNumber = 2
	must(s.SavePlanItem(ctx, changed, &item))
	got, err := s.PlanItem(ctx, 1, 1, 2)
	must(err)
	if got != changed {
		t.Fatal(got)
	}
	loads, err := s.SubjectLoad(ctx, 1)
	must(err)
	if len(loads) != 1 || loads[0].Hours != 72 || loads[0].Specialty != "CS" {
		t.Fatal(loads)
	}
	count, err := s.CountStudents(ctx, domain.DayStudyForm)
	must(err)
	if count != 1 {
		t.Fatal(count)
	}
	grade := domain.Grade{AcademicYear: 2026, SemesterNumber: 2, StudentID: 1, SubjectID: 1, Value: domain.FiveGradeValue}
	must(s.SaveGrade(ctx, grade))
	if err := s.SaveGrade(ctx, grade); !errors.Is(err, repository.ErrConstraint) {
		t.Fatal(err)
	}
	grade.ID = 1
	grade.Value = domain.FourGradeValue
	must(s.SaveGrade(ctx, grade))
	saved, err := s.Grade(ctx, 1)
	must(err)
	if saved != grade {
		t.Fatal(saved)
	}
}
