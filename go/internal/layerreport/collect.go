package layerreport

import (
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

func Collect(cycles []lanetime.Cycle) Collected {
	out := Collected{Segments: map[Segment][]float64{}, Residual: map[string]Residual{}}
	for _, c := range cycles {
		path, err := PathOf(c)
		if err != nil {
			out.Skipped = append(out.Skipped, c.ID)
			continue
		}
		if len(path) > 0 {
			out.add(path)
		}
	}
	return out
}

func (c *Collected) add(path []OnPath) {
	c.Cycles++
	perCycle := map[Segment]time.Duration{}
	for _, n := range path {
		switch n.Segment.Layer {
		case layerLane:
			c.Lane = append(c.Lane, n.Wall.Seconds())
		case layerPhase:
			perCycle[n.Segment] += n.Wall
			r := c.Residual[n.Segment.Name]
			c.Residual[n.Segment.Name] = Residual{Self: r.Self + n.Exclusive, Wall: r.Wall + n.Wall}
		default:
			perCycle[n.Segment] += n.Exclusive
		}
	}
	for seg, d := range perCycle {
		c.Segments[seg] = append(c.Segments[seg], d.Seconds())
	}
}

func (c Collected) Series(layer, name string) []float64 {
	if layer == layerLane {
		return c.Lane
	}
	return c.Segments[Segment{Layer: layer, Name: name}]
}
