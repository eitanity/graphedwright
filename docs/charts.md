# Charts

The `chart` package draws charts beside your graphs: a plot of series
on two axes, bars, a histogram, a tornado and a heat table. You give it
plain values; it writes SVG text, the same byte for byte on every
platform and toolchain, and the same values as an HTML table you can
show beside the chart or instead of it. It knows nothing about what
the values mean: an error band, a level to mark or a sort order is
something you give it.

```go
import "code.eitanity.com/graphedwright/chart"

r, err := chart.New(chart.DefaultCaps()) // make once; drawing allocates nothing
err = r.Plot(w, chart.Plot{
	Title: "The chance a period's total reaches each value",
	X: chart.Axis{Label: "total", Scale: chart.Log, Format: chart.Format{Style: chart.Compact, Prefix: "€"}},
	Y: chart.Axis{Label: "chance", Scale: chart.Log, Format: chart.Format{Style: chart.Percent, Digits: 1}},
	Series: []chart.Series{{Name: "total", X: xs, Y: ps, Lo: lo, Hi: hi}},
	Marks:  []chart.Mark{{X: x10, Y: 0.1, Label: "1 in 10"}},
})
err = r.PlotTable(w, plot) // the same values as a <table>
```

[`chart/example_test.go`](../chart/example_test.go) holds a runnable
version.

## The kinds

| Draw | Table | What it shows |
|---|---|---|
| `Plot` | `PlotTable` | series of points on two axes, linear, log or symmetric log, each a line, dots or both, with an optional band, labelled marks and reference lines |
| `Bars` | `BarsTable` | a value per label in one or two series, as given or largest first, with an optional "others" row |
| `Histogram` | `HistogramTable` | counts in bins between rising edges, on linear or symmetric log axes |
| `Tornado` | `TornadoTable` | each input's outcome at its low and its high setting, against a base, widest at the top. A long label is wrapped, and the labels' column widened for it while the bars keep 120 of the 400 units, so every label is drawn whole |
| `Heat` | `HeatTable` | a cell per row and column, shaded from 0 to the largest |

A plot covers several familiar charts:

- **An exceedance curve:** both axes `Log`, the chance against the
  value, the band your ±2 standard errors (`Lo`, `Hi`), the marks your
  levels.
- **A scatter or line of two figures:** linear axes, `Draw: chart.Points`
  or `chart.Line`.
- **A fan over periods:** the periods across, a `Line` with its band
  for the mean, and a `Points` series for exact points.

On a log axis a value of 0 or less is left out, with its point.

**Zeros beside values over many decades.** Use a symmetric log axis,
`SymLog`, for a quantity that is often exactly zero, or of either sign,
and otherwise runs over many decades, such as a year's losses:

```go
X: chart.Axis{Label: "loss", Scale: chart.SymLog, Threshold: 1000}
```

It is close to linear within `Threshold` of zero and logarithmic past
it: a value x is drawn at sign(x) · log10(1 + |x| / `Threshold`). So
zero has a place, negative values mirror positive ones, and there is no
break in between. `Threshold` must be above 0; a chart without one is
refused. Choose the size below which differences stop mattering, and
preferably a power of ten, which spaces the ticks evenly: a threshold
of 900 has a tick right beside the one at 1,000. A histogram takes
`SymLog` on either axis, and its first bin may begin at 0; it takes no
`Log` axis.

**Where an axis ends.** A linear axis whose range is found from the
values runs out to the ticks either side. A log axis ends at the least
and the greatest value drawn, bands and marks included, with nothing
added, so the data fill the plot: a curve from 0.04% to 100% is drawn
from 0.04%, not from 0.01%. A single value takes the decade that holds
it. A range you fix with `Min` and `Max` is used as given, on either
scale. A symmetric log axis ends as a log axis does, except that a
single value within the threshold takes the part from 0 to it.

A log axis's ticks lie inside its range, and need not fall at its ends:

- the powers of ten, when there are three or more;
- otherwise 1, 2 and 5 times each power, when there are two or more;
- otherwise the steps of a linear axis, so 0.2 to 0.3 has ticks at
  0.2, 0.22, … 0.3, still spaced as on a log scale.

A symmetric log axis's ticks lie inside its range too: 0, the threshold
either side of it and the powers of ten past that, when there are two or
more, and otherwise the steps of a linear axis. Data up to 5,000 have no
tick at 10,000; fix the range to 10,000 to have one.

No two ticks of an axis read the same. A linear axis takes a step as
large as its `Format` can tell apart, so whole numbers get whole steps.
Where the values are too close for that, and on the other scales, the
ticks are written with more digits, for the ticks alone.

**Setting the ticks.** An axis chooses its ticks unless you do:

```go
X: chart.Axis{Label: "hour", Max: 24, Step: 6, Minor: 3}       // 0, 6, 12, 18, 24, and a mark every 2
Y: chart.Axis{Scale: chart.Log, Ticks: []float64{1, 50, 1000}} // these alone
```

- `Step` is the step of a linear axis. A range found from the values
  runs out to a whole number of steps.
- `Ticks` lists the ticks of an axis on any scale, rising. Those outside
  the range are not drawn, so fix the range when you want ticks past the
  values. A linear range found then ends at the values.
- `Minor`, from 2 to 10, adds minor ticks: short marks on the axis with
  no label and no grid line. On a linear axis it is the number of parts
  to each step. On the others any value above 1 puts them at 2 to 9
  times each power of ten, on a symmetric log axis only past the
  threshold. None are drawn where they would stand closer than 2 units,
  which on a log axis is about five decades up or eight across.

An axis has at most 64 ticks. A chart that asks for more is refused.

**Values outside a range you fix.** Lines, bands and a histogram's bars
are cut at the edge of the plot, and dots, marks and reference lines
outside it are left out. The table still lists every value.

**Reference lines.** `RefLines` draws a line across a plot at a value of
Y, or up it at one of X: a limit, a budget, a mean. Its label goes at
the first place along the line that is clear of the series, and its
value counts towards a range found.

```go
RefLines: []chart.RefLine{{At: 700, Label: "limit"}, {OnX: true, At: 14, Label: "shift ends"}}
```

**Naming the series.** More than one series are named in a legend, whose
keys are drawn as the series are. With `EndNames` each name is written
beside the end of its line instead, which is easier to follow; if two
names would overlap there, or cross a line, the plot goes back to the
legend. Up to four series are told apart without colour by the default
stylesheet, lines by their dashes and dots by being filled or hollow,
large or small. Some readers take a dashed line for a forecast; to draw
them all solid, set `stroke-dasharray: none` on `.gw-chart .s2 .line`,
`.gw-chart .s3 .line` and `.gw-chart .s4 .line`, and use `EndNames`.

**Where a mark's label goes.** It goes in the first of four places
whose box crosses no series line, dot, mark or label already placed,
and stays inside the plot: below left (the first choice), above right,
above left, then below right. A band or a grid line may be crossed.
The box uses the estimated width of the label's text. When none of
the four is clear, the label goes to the nearest clear place further
out, and a thin line (class `mark-leader`) joins it to its mark. If
there is none, the label stays below left.

## Formats

A `Format` says how values are written, in the ticks, the labels, the
hover titles and the table:

| Style | `Digits` | 0.1234 | 45 600 |
|---|---|---|---|
| `Number` | decimals | `0` (0), `0.12` (2) | `45600` (0) |
| `Percent` | significant digits (2 if 0) | `12%` | — |
| `Compact` | significant digits (2 if 0) | `0.12` | `46k`, `45.6k` (3) |

`Prefix` and `Suffix` go either side: `€`, ` days`, ` pp`. There is no
format function: a chart is plain values, so it can be saved, compared
and replayed.

## Styling

A chart writes classes, never colours. `chart.Stylesheet` is a default
for the page (or a file to copy): two series colours that pass the
colour-vision checks, a one-hue ramp for heat cells, and a table style.

| Class | On |
|---|---|
| `gw-chart chart-plot` (`-bars`, `-histogram`, `-tornado`, `-heat`) | the `<svg>` |
| `series s1`, `s2`, … | a plot's series, in the order given; bars of a series carry `s1` or `s2` too |
| `line`, `band`, `point` | a series's line, band and dots |
| `mark`, `mark-label` | a mark and its label |
| `ref x`, `ref y`, `ref-label` | a reference line and its label |
| `key s1`, `s2`, … | a plot's legend key, holding a `line`, a `point` or both |
| `series-name` | a series's name beside the end of its line |
| `grid`, `axis`, `tick`, `minor`, `axis-label` | the frame |
| `low`, `high`, `base` | a tornado's two ends and its base line |
| `ramp-0` … `ramp-6`, `on-light`, `on-dark` | a heat cell's shade and its text |
| `hit` | a strip over each point of a line drawn alone, for hover |
| `gw-chart-table chart-…` | the `<table>` |

Every mark has a `<title>` the browser shows on hover. A text cut to fit
has its whole text as its title. A chart has no `id`s, so a page can
hold any number.

## Limits and refusals

`chart.New(caps)` makes everything up front: `Points` (a plot's points
together, a histogram's bins, a heat table's cells), `Series` (a plot's
series, marks and reference lines together), `Rows` (bars, tornado rows, heat rows and
columns each) and `Text` (the bytes of every string). A chart past one
is refused, with an error naming it, before anything is written.

A chart is also refused for:

- a value that is not finite (`NaN`, `±Inf`), except a heat cell's
  `NaN`, which is an empty cell;
- a value past 1e30 in size;
- lengths that do not match, and histogram edges or `Ticks` that do not
  rise;
- a `Step` on a log axis, both a `Step` and `Ticks`, or more than 64
  ticks;
- text that is not UTF-8;
- nothing to draw (`chart.ErrEmpty`).

The browser's JavaScript object has no charts; draw them from Go.
