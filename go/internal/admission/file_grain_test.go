package admission_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
)

func fileGrainRecorder(a admission.Admitter) (admission.Admitter, *[]admission.ShadowAdmission) {
	records := &[]admission.ShadowAdmission{}
	a.OnFileGrain = func(s admission.ShadowAdmission) { *records = append(*records, s) }
	return a, records
}

func TestAdmit_FileGrainRecordsThePairAndTheCellsOfALaneAdmittedBesideAnotherFileOfTheSamePackage(t *testing.T) {
	t.Parallel()
	eachRule(t, func(t *testing.T, optimistic bool) {
		a, records := fileGrainRecorder(fileCellAdmitter(t, optimistic, "cmd/evolve"))
		held := []admission.Holding{{Lane: "lane-1", Todo: todo("x", evolveA)}}

		admitted, waiting := a.Admit(held, []fleet.Todo{todo("y", evolveB)}, 32)

		if got := ids(admitted); !reflect.DeepEqual(got, []string{"y"}) || len(waiting) != 0 {
			t.Fatalf("admitted = %v, waiting = %+v, want y admitted at file grain", got, waiting)
		}
		if len(*records) != 1 {
			t.Fatalf("file-grain records = %+v, want exactly one for y", *records)
		}
		got := (*records)[0]
		if got.ID != "y" || got.HeldBy != "lane-1" || !reflect.DeepEqual(got.Cells, admitted[0].Cells) || got.Rank != admitted[0].Rank || got.Reason == "" {
			t.Errorf("record = %+v, want y beside lane-1 with the admitted cells %v, rank %d and a reason", got, admitted[0].Cells, admitted[0].Rank)
		}
		if !strings.Contains(strings.Join(got.Cells, ","), "cmd/evolve/b.go") {
			t.Errorf("cells = %v, want the file cell cmd/evolve/b.go", got.Cells)
		}
	})
}

func TestAdmit_FileGrainNamesTheEarlierCandidateOfTheSameFillAsTheHolder(t *testing.T) {
	t.Parallel()
	a, records := fileGrainRecorder(fileCellAdmitter(t, false, "cmd/evolve"))

	admitted, _ := a.Admit(nil, []fleet.Todo{todo("x", evolveA), todo("y", evolveB)}, 32)

	if got := ids(admitted); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Fatalf("admitted = %v, want both", got)
	}
	if len(*records) != 1 || (*records)[0].ID != "y" || (*records)[0].HeldBy != "x" {
		t.Fatalf("file-grain records = %+v, want one: y beside x (x had no lane beside it)", *records)
	}
}

func TestAdmit_FileGrainRecordsNothingWhenPackageGrainWouldAdmitTheLaneToo(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		fileCells []string
		held      []admission.Holding
		cand      fleet.Todo
		waits     bool
	}{
		"the same file":                    {[]string{"cmd/evolve"}, []admission.Holding{{Lane: "lane-1", Todo: todo("x", evolveA)}}, todo("y", evolveA), true},
		"another package":                  {[]string{"cmd/evolve"}, []admission.Holding{{Lane: "lane-1", Todo: todo("x", evolveA)}}, todo("y", "go/internal/quotastate/windows.go"), false},
		"a package outside file_cells":     {[]string{"cmd/evolve"}, []admission.Holding{{Lane: "lane-1", Todo: todo("x", "go/internal/quotastate/a.go")}}, todo("y", "go/internal/quotastate/b.go"), true},
		"file_cells empty":                 {nil, []admission.Holding{{Lane: "lane-1", Todo: todo("x", evolveA)}}, todo("y", evolveB), true},
		"no lane in flight and no sibling": {[]string{"cmd/evolve"}, nil, todo("y", evolveB), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			eachRule(t, func(t *testing.T, optimistic bool) {
				a, records := fileGrainRecorder(fileCellAdmitter(t, optimistic, tc.fileCells...))

				_, waiting := a.Admit(tc.held, []fleet.Todo{tc.cand}, 32)

				if (len(waiting) == 1) != tc.waits {
					t.Fatalf("waiting = %+v, want waits=%v", waiting, tc.waits)
				}
				if len(*records) != 0 {
					t.Errorf("file-grain records = %+v, want none: the pair is not admitted by file grain", *records)
				}
			})
		})
	}
}

func TestAdmit_FileGrainCallbackNeverChangesAnAdmitDecision(t *testing.T) {
	t.Parallel()
	pool := []fleet.Todo{todo("x", evolveA), todo("y", evolveB), todo("z", evolveA, evolveB), todo("w", "go/internal/quotastate/windows.go")}
	held := []admission.Holding{{Lane: "lane-1", Todo: todo("h", evolveB)}}
	eachRule(t, func(t *testing.T, optimistic bool) {
		bare := fileCellAdmitter(t, optimistic, "cmd/evolve")
		observed, _ := fileGrainRecorder(fileCellAdmitter(t, optimistic, "cmd/evolve"))

		wantAdmitted, wantWaiting := bare.Admit(held, pool, 32)
		gotAdmitted, gotWaiting := observed.Admit(held, pool, 32)

		if !reflect.DeepEqual(gotAdmitted, wantAdmitted) || !reflect.DeepEqual(gotWaiting, wantWaiting) {
			t.Errorf("with the callback admitted = %+v waiting = %+v, want admitted = %+v waiting = %+v", gotAdmitted, gotWaiting, wantAdmitted, wantWaiting)
		}
	})
}

func TestAdmit_FileGrainAReachOptimisticAdmissionIsRecordedOnceAndNotAsFileGrain(t *testing.T) {
	t.Parallel()
	a := admission.Admitter{Graph: admissionGraph(t), Optimistic: true, FileCells: []string{"cmd/evolve"}}
	var optimistic []admission.ShadowAdmission
	a.OnOptimistic = func(s admission.ShadowAdmission) { optimistic = append(optimistic, s) }
	a, records := fileGrainRecorder(a)
	held := []admission.Holding{{Lane: "lane-1", Todo: todo("h", "go/internal/fleet/f.go", evolveA)}}
	candidate := todo("c", "go/internal/inboxrank/i.go", evolveB)

	admitted, waiting := a.Admit(held, []fleet.Todo{candidate}, 32)

	if got := ids(admitted); !reflect.DeepEqual(got, []string{"c"}) || len(waiting) != 0 {
		t.Fatalf("admitted = %v, waiting = %+v, want c admitted by the optimistic rule", got, waiting)
	}
	if len(optimistic) != 1 || len(*records) != 0 {
		t.Errorf("optimistic = %+v, file-grain = %+v, want the pair counted once, as optimistic: the two populations stay disjoint", optimistic, *records)
	}
}
