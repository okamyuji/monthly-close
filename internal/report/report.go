// Package report turns the recorded results into Markdown tables.
package report

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/okamyuji/monthly-close/internal/generate"
	"github.com/okamyuji/monthly-close/internal/prompt"
	"github.com/okamyuji/monthly-close/internal/runner"
	"github.com/okamyuji/monthly-close/internal/score"
	"github.com/okamyuji/monthly-close/internal/warehouse"
)

// joinGrowth is how many times its input a join may grow locally before the
// statement is predicted to time out on Snowflake.
const joinGrowth = 10

// pair holds what the same record gave on both targets.
type pair[T any] struct{ local, real T }

// Markdown returns the tables. Every record needs a result from both targets.
func Markdown(scored []runner.Scored, scaled []runner.Scaled) (string, error) {
	scores, err := pairs(scored, func(s runner.Scored) (generate.Record, string) { return s.Record, s.Target })
	if err != nil {
		return "", err
	}
	costs, err := pairs(scaled, func(s runner.Scaled) (generate.Record, string) { return s.Record, s.Target })
	if err != nil {
		return "", err
	}
	return strings.Join([]string{
		byArm(scores), byClass(scores), byTask(scores), differences(scores), atScale(costs), predictions(costs),
	}, "\n"), nil
}

// pairs joins the results of the two targets on the whole record, SQL included.
func pairs[T any](results []T, identify func(T) (generate.Record, string)) ([]pair[T], error) {
	found := map[generate.Record]map[string]T{}
	var order []generate.Record
	for _, result := range results {
		r, target := identify(result)
		if found[r] == nil {
			found[r] = map[string]T{}
			order = append(order, r)
		}
		found[r][target] = result
	}
	var out []pair[T]
	for _, r := range order {
		local, okLocal := found[r][warehouse.Local]
		real, okReal := found[r][warehouse.Snowflake]
		if !okLocal || !okReal {
			return nil, fmt.Errorf("arm %d %s %s rep %d: no result from both targets", r.Arm, r.Task, r.Model, r.Rep)
		}
		out = append(out, pair[T]{local, real})
	}
	return out, nil
}

func byArm(scores []pair[runner.Scored]) string {
	var rows [][]string
	for _, arm := range arms(scores) {
		in := filter(scores, func(p pair[runner.Scored]) bool { return p.real.Arm == arm })
		cell := func(correct int) string {
			return fmt.Sprintf("%d/%d（%.0f%%）", correct, len(in), 100*float64(correct)/float64(len(in)))
		}
		rows = append(rows, []string{fmt.Sprint(arm),
			cell(count(in, func(p pair[runner.Scored]) bool { return p.local.Class == score.Correct })),
			cell(count(in, correct))})
	}
	return table("条件ごとの正解", []string{"条件", "fakesnow", "本物"}, rows)
}

func byClass(scores []pair[runner.Scored]) string {
	labels := map[string]bool{}
	for _, p := range scores {
		labels[label(p.real)] = true
	}
	var rows [][]string
	for _, l := range slices.Sorted(maps.Keys(labels)) {
		row := []string{l}
		for _, arm := range arms(scores) {
			row = append(row, fmt.Sprint(count(scores, func(p pair[runner.Scored]) bool { return p.real.Arm == arm && label(p.real) == l })))
		}
		rows = append(rows, row)
	}
	return table("本物での分類", armHeader("分類", scores), rows)
}

func byTask(scores []pair[runner.Scored]) string {
	var rows [][]string
	for _, task := range prompt.Tasks {
		in := filter(scores, func(p pair[runner.Scored]) bool { return p.real.Task == task })
		if len(in) == 0 {
			continue
		}
		row := []string{task}
		for _, arm := range arms(scores) {
			cell := filter(in, func(p pair[runner.Scored]) bool { return p.real.Arm == arm })
			row = append(row, fmt.Sprintf("%d/%d", count(cell, correct), len(cell)))
		}
		rows = append(rows, row)
	}
	return table("依頼ごとの本物での正解", armHeader("依頼", scores), rows)
}

func differences(scores []pair[runner.Scored]) string {
	counts := map[string]int{}
	for _, p := range scores {
		if local, real := label(p.local), label(p.real); local != real {
			counts[local+" | "+real]++
		}
	}
	var rows [][]string
	for _, change := range slices.Sorted(maps.Keys(counts)) {
		rows = append(rows, []string{change, fmt.Sprint(counts[change])})
	}
	return table("環境で分類が違ったSQL", []string{"fakesnow", "本物", "件数"}, rows)
}

func atScale(costs []pair[runner.Scaled]) string {
	rows := forEachTask(costs, func(in []pair[runner.Scaled]) []string {
		var seconds []float64
		for _, p := range in {
			if p.real.Outcome == runner.Finished {
				seconds = append(seconds, p.real.Seconds)
			}
		}
		timedOut := count(in, func(p pair[runner.Scaled]) bool { return p.real.Outcome == score.TimedOut })
		return []string{fmt.Sprint(len(in)), fmt.Sprint(len(seconds)), fmt.Sprint(timedOut),
			fmt.Sprint(len(in) - len(seconds) - timedOut), median(seconds)}
	})
	title := "大きなデータでの実行"
	if len(costs) > 0 {
		title += fmt.Sprintf("\n\n本物は%d行、ローカルは%d行です。", costs[0].real.Rows, costs[0].local.Rows)
	}
	return table(title, []string{"依頼", "件数", "完走", "打ち切り", "その他", "完走の中央値（秒）"}, rows)
}

func predictions(costs []pair[runner.Scaled]) string {
	rows := forEachTask(costs, func(in []pair[runner.Scaled]) []string {
		type outcome struct{ predicted, actual bool }
		counts := map[outcome]int{}
		unmeasured := 0
		for _, p := range in {
			predicted, ok := predictTimeout(p.local)
			if !ok {
				unmeasured++
				continue
			}
			counts[outcome{predicted, p.real.Outcome == score.TimedOut}]++
		}
		return []string{
			fmt.Sprint(counts[outcome{true, true}] + counts[outcome{false, false}]),
			fmt.Sprint(counts[outcome{false, true}]), fmt.Sprint(counts[outcome{true, false}]), fmt.Sprint(unmeasured),
		}
	})
	return table("ローカルでの打ち切りの予測", []string{"依頼", "的中", "見逃し", "止めすぎ", "未計測"}, rows)
}

// predictTimeout reports whether the local run points to a timeout on
// Snowflake, and whether it says anything at all.
func predictTimeout(local runner.Scaled) (timeout, ok bool) {
	if local.Outcome == score.TimedOut {
		return true, true
	}
	if local.MaxJoinRows == nil {
		return false, false
	}
	return *local.MaxJoinRows > joinGrowth*float64(local.Rows), true
}

func forEachTask(costs []pair[runner.Scaled], cells func([]pair[runner.Scaled]) []string) [][]string {
	var rows [][]string
	for _, task := range prompt.Tasks {
		in := filter(costs, func(p pair[runner.Scaled]) bool { return p.real.Task == task })
		if len(in) > 0 {
			rows = append(rows, append([]string{task}, cells(in)...))
		}
	}
	return rows
}

func correct(p pair[runner.Scored]) bool { return p.real.Class == score.Correct }

func label(s runner.Scored) string {
	if s.Cause == "" {
		return s.Class
	}
	return s.Class + "（" + s.Cause + "）"
}

func arms(scores []pair[runner.Scored]) []int {
	return filter(prompt.Arms, func(arm int) bool {
		return slices.ContainsFunc(scores, func(p pair[runner.Scored]) bool { return p.real.Arm == arm })
	})
}

func armHeader(first string, scores []pair[runner.Scored]) []string {
	header := []string{first}
	for _, arm := range arms(scores) {
		header = append(header, fmt.Sprintf("条件%d", arm))
	}
	return header
}

func filter[T any](list []T, keep func(T) bool) []T {
	var out []T
	for _, v := range list {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

func count[T any](list []T, match func(T) bool) int { return len(filter(list, match)) }

func median(seconds []float64) string {
	if len(seconds) == 0 {
		return "-"
	}
	slices.Sort(seconds)
	half := len(seconds) / 2
	return fmt.Sprintf("%.2f", (seconds[half]+seconds[(len(seconds)-1)/2])/2)
}

func table(title string, header []string, rows [][]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n| %s |\n|%s\n", title, strings.Join(header, " | "), strings.Repeat("---|", len(header)))
	for _, row := range rows {
		fmt.Fprintf(&b, "| %s |\n", strings.Join(row, " | "))
	}
	return b.String()
}
