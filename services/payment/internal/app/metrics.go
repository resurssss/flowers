package app

import (
	"github.com/prometheus/client_golang/prometheus"

	"bloomy.local/pkg/domain"
)

// Metrics are the business metrics of Payment, shown on the Grafana dashboard.
// Counters of one replica; the dashboard sums the replicas.
type Metrics struct {
	payments    *prometheus.CounterVec // by the status a payment got
	revenue     prometheus.Counter     // kopecks taken
	refunds     prometheus.Counter
	refundedSum prometheus.Counter // kopecks returned
}

// NewMetrics creates the metrics and registers them; reg may be nil (tests).
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		payments: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bloomy_payments_total", Help: "Payments by the status they got: succeeded, failed, pending, voided.",
		}, []string{"status"}),
		revenue: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_payment_revenue_kopecks_total", Help: "Money taken by successful payments, in kopecks.",
		}),
		refunds: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_refunds_total", Help: "Refunds made.",
		}),
		refundedSum: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bloomy_refunded_kopecks_total", Help: "Money returned by refunds, in kopecks.",
		}),
	}
	for _, s := range []string{domain.PaymentSucceeded, domain.PaymentFailed, domain.PaymentPending, domain.PaymentVoided} {
		m.payments.WithLabelValues(s) // show zeros from the start
	}
	if reg != nil {
		reg.MustRegister(m.payments, m.revenue, m.refunds, m.refundedSum)
	}
	return m
}

func (m *Metrics) paymentCreated(status string, amount int64) {
	m.payments.WithLabelValues(status).Inc()
	if status == domain.PaymentSucceeded {
		m.revenue.Add(float64(amount))
	}
}

// settled: a pending payment became succeeded.
func (m *Metrics) settled(amount int64) {
	m.payments.WithLabelValues(domain.PaymentSucceeded).Inc()
	m.revenue.Add(float64(amount))
}

// declined: a pending payment was refused on the bank page.
func (m *Metrics) declined() { m.payments.WithLabelValues(domain.PaymentFailed).Inc() }

func (m *Metrics) voidDone() { m.payments.WithLabelValues(domain.PaymentVoided).Inc() }

func (m *Metrics) refunded(amount int64) {
	m.refunds.Inc()
	m.refundedSum.Add(float64(amount))
}
