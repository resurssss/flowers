package app

import (
	"github.com/prometheus/client_golang/prometheus"
)

// Metrics are the business metrics of Order, shown on the Grafana dashboard.
// Counters of one replica; the dashboard sums the replicas.
type Metrics struct {
	created     prometheus.Counter
	paid        prometheus.Counter
	revenue     prometheus.Counter
	cancelled   *prometheus.CounterVec
	refunds     prometheus.Counter
	transitions *prometheus.CounterVec
}

// NewMetrics creates the metrics and registers them; reg may be nil (tests).
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		created: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_orders_created_total", Help: "Orders accepted for processing (the saga started).",
		}),
		paid: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_orders_paid_total", Help: "Orders that were paid.",
		}),
		revenue: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_order_revenue_kopecks_total", Help: "Total of the paid orders, in kopecks.",
		}),
		cancelled: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bloomy_orders_cancelled_total", Help: "Cancelled orders by reason.",
		}, []string{"reason"}),
		refunds: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_order_refunds_total", Help: "Orders whose money came back (refund_status = refunded).",
		}),
		transitions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bloomy_order_status_transitions_total", Help: "Status changes by the new status.",
		}, []string{"status"}),
	}
	if reg != nil {
		reg.MustRegister(m.created, m.paid, m.revenue, m.cancelled, m.refunds, m.transitions)
	}
	return m
}
