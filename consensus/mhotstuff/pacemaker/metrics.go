package pacemaker

import (
	"time"

	"github.com/ethereum/go-ethereum/metrics"
)

type HotStuffMetrics struct {
	// view где находиться блок на PREPARE
	PrepareView metrics.Gauge
	// среднее время коммита одного блока
	CommitTime metrics.Histogram
	// текущий view
	CurrentView metrics.Gauge
	// время последнего коммита блока
	lastCommitTime time.Time
}

// NewHotStuffMetrics создает новые метрики HotStuff.
func NewHotStuffMetrics() *HotStuffMetrics {
	return &HotStuffMetrics{
		PrepareView: metrics.NewGauge(),
		CommitTime:  metrics.NewHistogram(metrics.NewExpDecaySample(1028, 0.015)),
		CurrentView: metrics.NewGauge(),
	}
}
