package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"project-sentinel/internal/news2"
)

const (
	StatusOpen             = "open"
	StatusAcknowledged     = "acknowledged"
	StatusActionDocumented = "action_documented"
	StatusResolved         = "resolved"

	ReadingPending   = "pending"
	ReadingConfirmed = "confirmed"
	ReadingRejected  = "rejected"

	QualityGood = "good"
	QualityPoor = "poor"

	MonitoringOK            = "ok"
	MonitoringOverdue       = "overdue"
	MonitoringNeverObserved = "never_observed"
	MonitoringDataError     = "data_error"

	maxReadingAge = 10 * time.Minute
	maxClockSkew  = time.Minute
)

const AlertRiskOverdue news2.Risk = "overdue"

type HealthResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type Patient struct {
	ID        string `json:"id"`
	FirstName string `json:"first_name"`
	Age       int    `json:"age"`
	Ward      string `json:"ward"`
}

type Observation struct {
	ID               string               `json:"id"`
	PatientID        string               `json:"patient_id"`
	Source           string               `json:"source"`
	RecordedBy       string               `json:"recorded_by"`
	RespiratoryRate  *int                 `json:"respiratory_rate"`
	OxygenSaturation *int                 `json:"oxygen_saturation"`
	SpO2Scale        int                  `json:"spo2_scale"`
	OnOxygen         *bool                `json:"on_oxygen"`
	SystolicBP       *int                 `json:"systolic_bp"`
	HeartRate        *int                 `json:"heart_rate"`
	Consciousness    *news2.Consciousness `json:"consciousness"`
	Temperature      *float64             `json:"temperature"`
	RecordedAt       time.Time            `json:"recorded_at"`
}

type ScoreSummary struct {
	Total       int            `json:"total"`
	Risk        news2.Risk     `json:"risk"`
	SingleThree bool           `json:"single_three"`
	Complete    bool           `json:"complete"`
	Missing     []string       `json:"missing"`
	Scores      map[string]int `json:"scores"`
}

type ObservationResponse struct {
	Observation Observation  `json:"observation"`
	Score       ScoreSummary `json:"score"`
	Alert       *Alert       `json:"alert"`
}

type Alert struct {
	ID             string     `json:"id"`
	PatientID      string     `json:"patient_id"`
	ObservationID  string     `json:"observation_id"`
	Risk           news2.Risk `json:"risk"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	Escalated      bool       `json:"escalated"`
	EscalatedAt    *time.Time `json:"escalated_at"`
	AcknowledgedBy string     `json:"acknowledged_by"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	ActionTaken    string     `json:"action_taken"`
	ActionAt       *time.Time `json:"action_at"`
}

type DeviceReading struct {
	ID               string     `json:"id"`
	PatientID        string     `json:"patient_id"`
	DeviceID         string     `json:"device_id"`
	MeasuredAt       time.Time  `json:"measured_at"`
	ReceivedAt       time.Time  `json:"received_at"`
	SignalQuality    string     `json:"signal_quality"`
	RespiratoryRate  *int       `json:"respiratory_rate"`
	OxygenSaturation *int       `json:"oxygen_saturation"`
	SystolicBP       *int       `json:"systolic_bp"`
	HeartRate        *int       `json:"heart_rate"`
	Temperature      *float64   `json:"temperature"`
	Status           string     `json:"status"`
	ObservationID    string     `json:"observation_id"`
	ReviewedBy       string     `json:"reviewed_by"`
	ReviewedAt       *time.Time `json:"reviewed_at"`
}

type MonitoringStatus struct {
	PatientID         string     `json:"patient_id"`
	FirstName         string     `json:"first_name"`
	Ward              string     `json:"ward"`
	LastObservationID string     `json:"last_observation_id"`
	LastObservedAt    *time.Time `json:"last_observed_at"`
	Total             int        `json:"total"`
	Risk              news2.Risk `json:"risk"`
	Frequency         string     `json:"frequency"`
	DueAt             *time.Time `json:"due_at"`
	Status            string     `json:"status"`
	OverdueMinutes    int        `json:"overdue_minutes"`
}

var db *sql.DB

type invalidInputError struct {
	err error
}

func (e invalidInputError) Error() string {
	return e.err.Error()
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const deviceReadingColumns = "id, patient_id, device_id, measured_at, received_at, signal_quality, respiratory_rate, oxygen_saturation, systolic_bp, heart_rate, temperature, status, observation_id, reviewed_by, reviewed_at"

const alertColumns = "id, patient_id, observation_id, risk, reason, status, created_at, escalated, escalated_at, acknowledged_by, acknowledged_at, action_taken, action_at"

const observationColumns = "id, patient_id, source, recorded_by, respiratory_rate, oxygen_saturation, spo2_scale, on_oxygen, systolic_bp, heart_rate, consciousness, temperature, recorded_at"

func writeSaveError(w http.ResponseWriter, err error) {
	var invalid invalidInputError
	if errors.As(err, &invalid) {
		http.Error(w, invalid.Error(), http.StatusBadRequest)
		return
	}
	serverError(w, err)
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("database error: %v", err)
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := HealthResponse{
		Status:  "ok",
		Message: "Project Sentinel backend is running",
	}

	w.Header().Set("Content-Type", "application/json")
	if err := db.PingContext(r.Context()); err != nil {
		response = HealthResponse{
			Status:  "error",
			Message: "Database is not reachable",
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	json.NewEncoder(w).Encode(response)
}

func listPatients(ctx context.Context) ([]Patient, error) {
	rows, err := db.QueryContext(ctx, "SELECT id, first_name, age, ward FROM patients ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Patient{}
	for rows.Next() {
		var p Patient
		if err := rows.Scan(&p.ID, &p.FirstName, &p.Age, &p.Ward); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func patientsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		path := strings.TrimPrefix(r.URL.Path, "/api/patients")

		if path == "" || path == "/" {
			list, err := listPatients(r.Context())
			if err != nil {
				serverError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(list)
			return
		}

		patientID := strings.TrimPrefix(path, "/")

		var patient Patient
		err := db.QueryRowContext(r.Context(),
			"SELECT id, first_name, age, ward FROM patients WHERE id = $1", patientID,
		).Scan(&patient.ID, &patient.FirstName, &patient.Age, &patient.Ward)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Patient not found", http.StatusNotFound)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(patient)

	case http.MethodPost:
		var patient Patient

		err := json.NewDecoder(r.Body).Decode(&patient)
		if err != nil {
			http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
			return
		}

		if patient.FirstName == "" || patient.Age <= 0 || patient.Ward == "" {
			http.Error(w, "First name, a positive age, and ward are required", http.StatusBadRequest)
			return
		}

		var n int
		err = db.QueryRowContext(r.Context(), "SELECT nextval('patient_seq')").Scan(&n)
		if err != nil {
			serverError(w, err)
			return
		}
		patient.ID = fmt.Sprintf("P%03d", n)

		_, err = db.ExecContext(r.Context(),
			"INSERT INTO patients (id, first_name, age, ward) VALUES ($1, $2, $3, $4)",
			patient.ID, patient.FirstName, patient.Age, patient.Ward)
		if err != nil {
			serverError(w, err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(patient)

	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func patientExists(id string) bool {
	var exists bool
	err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM patients WHERE id = $1)", id).Scan(&exists)
	if err != nil {
		log.Printf("database error: %v", err)
		return false
	}
	return exists
}

func inputFromObservation(obs Observation) news2.Input {
	return news2.Input{
		RespirationRate: obs.RespiratoryRate,
		SpO2:            obs.OxygenSaturation,
		SpO2Scale:       news2.SpO2Scale(obs.SpO2Scale),
		OnOxygen:        obs.OnOxygen,
		SystolicBP:      obs.SystolicBP,
		Pulse:           obs.HeartRate,
		Consciousness:   obs.Consciousness,
		Temperature:     obs.Temperature,
	}
}

func hasOpenAlert(ctx context.Context, q queryer, patientID string, risk news2.Risk) (bool, error) {
	var exists bool
	err := q.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM alerts WHERE patient_id = $1 AND risk = $2 AND status = $3)",
		patientID, risk, StatusOpen).Scan(&exists)
	return exists, err
}

func scanAlert(row rowScanner) (Alert, error) {
	var a Alert
	var observationID sql.NullString
	err := row.Scan(
		&a.ID, &a.PatientID, &observationID, &a.Risk, &a.Reason, &a.Status,
		&a.CreatedAt, &a.Escalated, &a.EscalatedAt,
		&a.AcknowledgedBy, &a.AcknowledgedAt, &a.ActionTaken, &a.ActionAt,
	)
	a.ObservationID = observationID.String
	return a, err
}

func scanDeviceReading(row rowScanner) (DeviceReading, error) {
	var d DeviceReading
	var observationID sql.NullString
	err := row.Scan(
		&d.ID, &d.PatientID, &d.DeviceID, &d.MeasuredAt, &d.ReceivedAt, &d.SignalQuality,
		&d.RespiratoryRate, &d.OxygenSaturation, &d.SystolicBP, &d.HeartRate, &d.Temperature,
		&d.Status, &observationID, &d.ReviewedBy, &d.ReviewedAt,
	)
	d.ObservationID = observationID.String
	return d, err
}

func scanObservation(row rowScanner) (Observation, error) {
	var o Observation
	err := row.Scan(
		&o.ID, &o.PatientID, &o.Source, &o.RecordedBy,
		&o.RespiratoryRate, &o.OxygenSaturation, &o.SpO2Scale, &o.OnOxygen,
		&o.SystolicBP, &o.HeartRate, &o.Consciousness, &o.Temperature,
		&o.RecordedAt,
	)
	return o, err
}

func latestObservation(ctx context.Context, patientID string) (*Observation, error) {
	row := db.QueryRowContext(ctx,
		"SELECT "+observationColumns+" FROM observations WHERE patient_id = $1 ORDER BY recorded_at DESC, id DESC LIMIT 1",
		patientID)
	obs, err := scanObservation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &obs, nil
}

func saveObservation(ctx context.Context, patientID string, obs Observation) (ObservationResponse, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ObservationResponse{}, err
	}
	defer tx.Rollback()

	response, err := saveObservationInTx(ctx, tx, patientID, obs)
	if err != nil {
		return ObservationResponse{}, err
	}

	if err := tx.Commit(); err != nil {
		return ObservationResponse{}, err
	}
	return response, nil
}

func saveObservationInTx(ctx context.Context, tx *sql.Tx, patientID string, obs Observation) (ObservationResponse, error) {
	result, err := news2.Calculate(inputFromObservation(obs))
	if err != nil {
		return ObservationResponse{}, invalidInputError{err}
	}

	var n int
	err = tx.QueryRowContext(ctx, "SELECT nextval('observation_seq')").Scan(&n)
	if err != nil {
		return ObservationResponse{}, err
	}

	obs.ID = fmt.Sprintf("O%04d", n)
	obs.PatientID = patientID
	obs.RecordedAt = time.Now()

	_, err = tx.ExecContext(ctx,
		"INSERT INTO observations ("+observationColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)",
		obs.ID, obs.PatientID, obs.Source, obs.RecordedBy,
		obs.RespiratoryRate, obs.OxygenSaturation, obs.SpO2Scale, obs.OnOxygen,
		obs.SystolicBP, obs.HeartRate, obs.Consciousness, obs.Temperature,
		obs.RecordedAt)
	if err != nil {
		return ObservationResponse{}, err
	}

	_, err = tx.ExecContext(ctx,
		"UPDATE alerts SET status = $1, action_taken = $2, action_at = $3 WHERE patient_id = $4 AND risk = $5 AND status IN ($6, $7)",
		StatusResolved, "Observation recorded: "+obs.ID, obs.RecordedAt, patientID, AlertRiskOverdue, StatusOpen, StatusAcknowledged)
	if err != nil {
		return ObservationResponse{}, err
	}

	missing := result.Missing
	if missing == nil {
		missing = []string{}
	}

	response := ObservationResponse{
		Observation: obs,
		Score: ScoreSummary{
			Total:       result.Total,
			Risk:        result.Risk,
			SingleThree: result.SingleThree,
			Complete:    result.Complete,
			Missing:     missing,
			Scores:      result.Scores,
		},
	}

	needsAlert := result.Risk == news2.RiskLowMedium ||
		result.Risk == news2.RiskMedium ||
		result.Risk == news2.RiskHigh

	if needsAlert {
		exists, err := hasOpenAlert(ctx, tx, patientID, result.Risk)
		if err != nil {
			return ObservationResponse{}, err
		}

		if !exists {
			reason := fmt.Sprintf("NEWS2 total %d, %s risk", result.Total, result.Risk)
			if result.SingleThree {
				reason += ", score of 3 in a single parameter"
			}
			if !result.Complete {
				reason += " (some readings missing, so the score may be higher)"
			}

			var m int
			err = tx.QueryRowContext(ctx, "SELECT nextval('alert_seq')").Scan(&m)
			if err != nil {
				return ObservationResponse{}, err
			}

			alert := Alert{
				ID:            fmt.Sprintf("A%04d", m),
				PatientID:     patientID,
				ObservationID: obs.ID,
				Risk:          result.Risk,
				Reason:        reason,
				Status:        StatusOpen,
				CreatedAt:     time.Now(),
			}

			res, err := tx.ExecContext(ctx,
				"INSERT INTO alerts (id, patient_id, observation_id, risk, reason, status, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (patient_id, risk) WHERE status = 'open' AND risk <> '' DO NOTHING",
				alert.ID, alert.PatientID, alert.ObservationID, alert.Risk, alert.Reason, alert.Status, alert.CreatedAt)
			if err != nil {
				return ObservationResponse{}, err
			}
			inserted, err := res.RowsAffected()
			if err != nil {
				return ObservationResponse{}, err
			}
			if inserted == 1 {
				response.Alert = &alert
			}
		}
	}

	return response, nil
}

func createObservationHandler(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	if !patientExists(patientID) {
		http.Error(w, "Patient not found", http.StatusNotFound)
		return
	}

	var obs Observation
	err := json.NewDecoder(r.Body).Decode(&obs)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}

	if obs.RespiratoryRate == nil && obs.OxygenSaturation == nil &&
		obs.SystolicBP == nil && obs.HeartRate == nil && obs.Temperature == nil &&
		obs.OnOxygen == nil && obs.Consciousness == nil {
		http.Error(w, "At least one measurement is required", http.StatusBadRequest)
		return
	}

	obs.Source = "manual"

	response, err := saveObservation(r.Context(), patientID, obs)
	if err != nil {
		writeSaveError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func listObservationsHandler(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	if !patientExists(patientID) {
		http.Error(w, "Patient not found", http.StatusNotFound)
		return
	}

	rows, err := db.QueryContext(r.Context(),
		"SELECT "+observationColumns+" FROM observations WHERE patient_id = $1 ORDER BY recorded_at, id",
		patientID)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	result := []Observation{}
	for rows.Next() {
		obs, err := scanObservation(rows)
		if err != nil {
			serverError(w, err)
			return
		}
		result = append(result, obs)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func alertStateError(w http.ResponseWriter, ctx context.Context, alertID string, message string) {
	var status string
	err := db.QueryRowContext(ctx, "SELECT status FROM alerts WHERE id = $1", alertID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Alert not found", http.StatusNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	http.Error(w, message, http.StatusConflict)
}

func createAlertHandler(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")

	var body struct {
		Reason string `json:"reason"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}
	if body.Reason == "" {
		http.Error(w, "A reason is required", http.StatusBadRequest)
		return
	}

	if !patientExists(patientID) {
		http.Error(w, "Patient not found", http.StatusNotFound)
		return
	}

	var n int
	err = db.QueryRowContext(r.Context(), "SELECT nextval('alert_seq')").Scan(&n)
	if err != nil {
		serverError(w, err)
		return
	}

	alert := Alert{
		ID:        fmt.Sprintf("A%04d", n),
		PatientID: patientID,
		Reason:    body.Reason,
		Status:    StatusOpen,
		CreatedAt: time.Now(),
	}

	_, err = db.ExecContext(r.Context(),
		"INSERT INTO alerts (id, patient_id, reason, status, created_at) VALUES ($1, $2, $3, $4, $5)",
		alert.ID, alert.PatientID, alert.Reason, alert.Status, alert.CreatedAt)
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(alert)
}

func listAlertsHandler(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")

	query := "SELECT " + alertColumns + " FROM alerts"
	args := []any{}
	if statusFilter != "" {
		query += " WHERE status = $1"
		args = append(args, statusFilter)
	}
	query += " ORDER BY created_at, id"

	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	result := []Alert{}
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			serverError(w, err)
			return
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func acknowledgeAlertHandler(w http.ResponseWriter, r *http.Request) {
	alertID := r.PathValue("id")

	var body struct {
		AcknowledgedBy string `json:"acknowledged_by"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}
	if body.AcknowledgedBy == "" {
		http.Error(w, "acknowledged_by is required", http.StatusBadRequest)
		return
	}

	row := db.QueryRowContext(r.Context(),
		"UPDATE alerts SET status = $1, acknowledged_by = $2, acknowledged_at = $3 WHERE id = $4 AND status = $5 RETURNING "+alertColumns,
		StatusAcknowledged, body.AcknowledgedBy, time.Now(), alertID, StatusOpen)
	alert, err := scanAlert(row)
	if errors.Is(err, sql.ErrNoRows) {
		alertStateError(w, r.Context(), alertID, "Alert is not open")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(alert)
}

func documentActionHandler(w http.ResponseWriter, r *http.Request) {
	alertID := r.PathValue("id")

	var body struct {
		ActionTaken string `json:"action_taken"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}
	if body.ActionTaken == "" {
		http.Error(w, "action_taken is required", http.StatusBadRequest)
		return
	}

	row := db.QueryRowContext(r.Context(),
		"UPDATE alerts SET status = $1, action_taken = $2, action_at = $3 WHERE id = $4 AND status = $5 RETURNING "+alertColumns,
		StatusActionDocumented, body.ActionTaken, time.Now(), alertID, StatusAcknowledged)
	alert, err := scanAlert(row)
	if errors.Is(err, sql.ErrNoRows) {
		alertStateError(w, r.Context(), alertID, "Alert must be acknowledged before an action is documented")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(alert)
}

func escalateOverdueHandler(w http.ResponseWriter, r *http.Request) {
	minutes, err := strconv.Atoi(r.URL.Query().Get("older_than_minutes"))
	if err != nil || minutes < 0 {
		http.Error(w, "older_than_minutes must be a number, 0 or more", http.StatusBadRequest)
		return
	}

	now := time.Now()
	cutoff := now.Add(-time.Duration(minutes) * time.Minute)

	rows, err := db.QueryContext(r.Context(),
		"UPDATE alerts SET escalated = TRUE, escalated_at = $1 WHERE status = $2 AND NOT escalated AND created_at <= $3 RETURNING "+alertColumns,
		now, StatusOpen, cutoff)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	result := []Alert{}
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			serverError(w, err)
			return
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func monitoringRule(res news2.Result) (time.Duration, string) {
	switch {
	case res.Risk == news2.RiskHigh:
		return time.Hour, "continuous monitoring required; recorded check every hour"
	case res.Risk == news2.RiskMedium, res.Risk == news2.RiskLowMedium:
		return time.Hour, "at least every hour"
	case res.Risk == news2.RiskIncomplete:
		return time.Hour, "readings were incomplete; full set due within the hour"
	case res.Total == 0:
		return 12 * time.Hour, "at least every 12 hours"
	default:
		return 4 * time.Hour, "at least every 4 hours"
	}
}

func monitoringFor(ctx context.Context, p Patient, at time.Time) MonitoringStatus {
	status := MonitoringStatus{
		PatientID: p.ID,
		FirstName: p.FirstName,
		Ward:      p.Ward,
		Status:    MonitoringNeverObserved,
	}

	last, err := latestObservation(ctx, p.ID)
	if err != nil {
		log.Printf("database error: %v", err)
		status.Status = MonitoringDataError
		return status
	}
	if last == nil {
		return status
	}

	res, err := news2.Calculate(inputFromObservation(*last))
	if err != nil {
		status.Status = MonitoringDataError
		return status
	}

	interval, frequency := monitoringRule(res)
	due := last.RecordedAt.Add(interval)

	status.LastObservationID = last.ID
	status.LastObservedAt = &last.RecordedAt
	status.Total = res.Total
	status.Risk = res.Risk
	status.Frequency = frequency
	status.DueAt = &due
	status.Status = MonitoringOK

	if at.After(due) {
		status.Status = MonitoringOverdue
		status.OverdueMinutes = int(at.Sub(due).Minutes())
	}
	return status
}

func parseAt(r *http.Request) (time.Time, error) {
	v := r.URL.Query().Get("at")
	if v == "" {
		return time.Now(), nil
	}
	return time.Parse(time.RFC3339, v)
}

func monitoringHandler(w http.ResponseWriter, r *http.Request) {
	at, err := parseAt(r)
	if err != nil {
		http.Error(w, "at must be a time like 2026-10-29T20:00:00Z", http.StatusBadRequest)
		return
	}
	statusFilter := r.URL.Query().Get("status")

	list, err := listPatients(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}

	result := []MonitoringStatus{}
	for _, p := range list {
		s := monitoringFor(r.Context(), p, at)
		if statusFilter == "" || s.Status == statusFilter {
			result = append(result, s)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func hasActiveOverdueAlert(ctx context.Context, patientID string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM alerts WHERE patient_id = $1 AND risk = $2 AND status IN ($3, $4))",
		patientID, AlertRiskOverdue, StatusOpen, StatusAcknowledged).Scan(&exists)
	return exists, err
}

func raiseOverdueAlerts(ctx context.Context, at time.Time) ([]Alert, error) {
	list, err := listPatients(ctx)
	if err != nil {
		return nil, err
	}

	created := []Alert{}
	for _, p := range list {
		s := monitoringFor(ctx, p, at)
		if s.Status != MonitoringOverdue {
			continue
		}

		active, err := hasActiveOverdueAlert(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if active {
			continue
		}

		var n int
		err = db.QueryRowContext(ctx, "SELECT nextval('alert_seq')").Scan(&n)
		if err != nil {
			return nil, err
		}

		alert := Alert{
			ID:            fmt.Sprintf("A%04d", n),
			PatientID:     p.ID,
			ObservationID: s.LastObservationID,
			Risk:          AlertRiskOverdue,
			Reason: fmt.Sprintf("Observations overdue by %d minutes (last NEWS2 total %d, %s risk; %s)",
				s.OverdueMinutes, s.Total, s.Risk, s.Frequency),
			Status:    StatusOpen,
			CreatedAt: time.Now(),
		}

		res, err := db.ExecContext(ctx,
			"INSERT INTO alerts (id, patient_id, observation_id, risk, reason, status, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (patient_id, risk) WHERE status = 'open' AND risk <> '' DO NOTHING",
			alert.ID, alert.PatientID, alert.ObservationID, alert.Risk, alert.Reason, alert.Status, alert.CreatedAt)
		if err != nil {
			return nil, err
		}
		inserted, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if inserted == 1 {
			created = append(created, alert)
		}
	}
	return created, nil
}

func raiseOverdueAlertsHandler(w http.ResponseWriter, r *http.Request) {
	at, err := parseAt(r)
	if err != nil {
		http.Error(w, "at must be a time like 2026-10-29T20:00:00Z", http.StatusBadRequest)
		return
	}

	created, err := raiseOverdueAlerts(r.Context(), at)
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(created)
}

func startOverdueWorker(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			created, err := raiseOverdueAlerts(context.Background(), time.Now())
			if err != nil {
				log.Printf("overdue check failed: %v", err)
				continue
			}
			for _, a := range created {
				log.Printf("overdue alert %s raised for patient %s", a.ID, a.PatientID)
			}
		}
	}()
}

func readingStateError(w http.ResponseWriter, ctx context.Context, readingID string) {
	var status string
	err := db.QueryRowContext(ctx, "SELECT status FROM device_readings WHERE id = $1", readingID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Device reading not found", http.StatusNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	http.Error(w, "Device reading is not pending", http.StatusConflict)
}

type deviceHandler func(w http.ResponseWriter, r *http.Request, deviceID string)

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func requireDevice(next deviceHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Device-Key")
		if key == "" {
			http.Error(w, "Device key required", http.StatusUnauthorized)
			return
		}

		var deviceID string
		err := db.QueryRowContext(r.Context(),
			"UPDATE devices SET last_seen_at = $1 WHERE key_hash = $2 AND active RETURNING id",
			time.Now(), hashKey(key)).Scan(&deviceID)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Invalid or revoked device key", http.StatusUnauthorized)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}

		next(w, r, deviceID)
	}
}

func createDeviceReadingHandler(w http.ResponseWriter, r *http.Request, deviceID string) {
	patientID := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)

	var reading DeviceReading
	err := json.NewDecoder(r.Body).Decode(&reading)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}

	if reading.DeviceID != "" && reading.DeviceID != deviceID {
		http.Error(w, "device_id does not match this key", http.StatusForbidden)
		return
	}
	reading.DeviceID = deviceID

	if reading.MeasuredAt.IsZero() {
		http.Error(w, "measured_at is required", http.StatusBadRequest)
		return
	}
	if reading.SignalQuality != QualityGood && reading.SignalQuality != QualityPoor {
		http.Error(w, "signal_quality must be good or poor", http.StatusBadRequest)
		return
	}
	if reading.RespiratoryRate == nil && reading.OxygenSaturation == nil &&
		reading.SystolicBP == nil && reading.HeartRate == nil && reading.Temperature == nil {
		http.Error(w, "At least one measurement is required", http.StatusBadRequest)
		return
	}

	if !patientExists(patientID) {
		http.Error(w, "Patient not found", http.StatusNotFound)
		return
	}

	now := time.Now()
	if reading.MeasuredAt.After(now.Add(maxClockSkew)) {
		http.Error(w, "measured_at is in the future", http.StatusBadRequest)
		return
	}

	_, err = news2.Calculate(news2.Input{
		RespirationRate: reading.RespiratoryRate,
		SpO2:            reading.OxygenSaturation,
		SystolicBP:      reading.SystolicBP,
		Pulse:           reading.HeartRate,
		Temperature:     reading.Temperature,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var n int
	err = db.QueryRowContext(r.Context(), "SELECT nextval('device_reading_seq')").Scan(&n)
	if err != nil {
		serverError(w, err)
		return
	}

	reading.ID = fmt.Sprintf("D%04d", n)
	reading.PatientID = patientID
	reading.ReceivedAt = now
	reading.Status = ReadingPending
	reading.ObservationID = ""
	reading.ReviewedBy = ""
	reading.ReviewedAt = nil

	_, err = db.ExecContext(r.Context(),
		"INSERT INTO device_readings (id, patient_id, device_id, measured_at, received_at, signal_quality, respiratory_rate, oxygen_saturation, systolic_bp, heart_rate, temperature, status) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)",
		reading.ID, reading.PatientID, reading.DeviceID, reading.MeasuredAt, reading.ReceivedAt, reading.SignalQuality,
		reading.RespiratoryRate, reading.OxygenSaturation, reading.SystolicBP, reading.HeartRate, reading.Temperature,
		reading.Status)
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(reading)
}

func listDeviceReadingsHandler(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")

	query := "SELECT " + deviceReadingColumns + " FROM device_readings"
	args := []any{}
	if statusFilter != "" {
		query += " WHERE status = $1"
		args = append(args, statusFilter)
	}
	query += " ORDER BY received_at, id"

	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	result := []DeviceReading{}
	for rows.Next() {
		d, err := scanDeviceReading(rows)
		if err != nil {
			serverError(w, err)
			return
		}
		result = append(result, d)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func confirmDeviceReadingHandler(w http.ResponseWriter, r *http.Request) {
	readingID := r.PathValue("id")

	var body struct {
		ConfirmedBy string `json:"confirmed_by"`
		Observation
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}
	if body.ConfirmedBy == "" {
		http.Error(w, "confirmed_by is required", http.StatusBadRequest)
		return
	}

	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()

	row := tx.QueryRowContext(r.Context(),
		"SELECT "+deviceReadingColumns+" FROM device_readings WHERE id = $1 FOR UPDATE", readingID)
	reading, err := scanDeviceReading(row)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Device reading not found", http.StatusNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	if reading.Status != ReadingPending {
		http.Error(w, "Device reading is not pending", http.StatusConflict)
		return
	}
	if reading.SignalQuality == QualityPoor {
		http.Error(w, "Poor signal quality: reject this reading and measure again", http.StatusConflict)
		return
	}
	if time.Since(reading.MeasuredAt) > maxReadingAge {
		http.Error(w, "Reading is too old: reject it and measure again", http.StatusConflict)
		return
	}

	obs := Observation{
		Source:           "device:" + reading.DeviceID,
		RecordedBy:       body.ConfirmedBy,
		RespiratoryRate:  reading.RespiratoryRate,
		OxygenSaturation: reading.OxygenSaturation,
		SystolicBP:       reading.SystolicBP,
		HeartRate:        reading.HeartRate,
		Temperature:      reading.Temperature,
		OnOxygen:         body.OnOxygen,
		Consciousness:    body.Consciousness,
		SpO2Scale:        body.SpO2Scale,
	}
	if body.RespiratoryRate != nil {
		obs.RespiratoryRate = body.RespiratoryRate
	}
	if body.OxygenSaturation != nil {
		obs.OxygenSaturation = body.OxygenSaturation
	}
	if body.SystolicBP != nil {
		obs.SystolicBP = body.SystolicBP
	}
	if body.HeartRate != nil {
		obs.HeartRate = body.HeartRate
	}
	if body.Temperature != nil {
		obs.Temperature = body.Temperature
	}

	response, err := saveObservationInTx(r.Context(), tx, reading.PatientID, obs)
	if err != nil {
		writeSaveError(w, err)
		return
	}

	_, err = tx.ExecContext(r.Context(),
		"UPDATE device_readings SET status = $1, observation_id = $2, reviewed_by = $3, reviewed_at = $4 WHERE id = $5",
		ReadingConfirmed, response.Observation.ID, body.ConfirmedBy, time.Now(), readingID)
	if err != nil {
		serverError(w, err)
		return
	}

	if err := tx.Commit(); err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func rejectDeviceReadingHandler(w http.ResponseWriter, r *http.Request) {
	readingID := r.PathValue("id")

	var body struct {
		RejectedBy string `json:"rejected_by"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		http.Error(w, "Invalid JSON request body", http.StatusBadRequest)
		return
	}
	if body.RejectedBy == "" {
		http.Error(w, "rejected_by is required", http.StatusBadRequest)
		return
	}

	row := db.QueryRowContext(r.Context(),
		"UPDATE device_readings SET status = $1, reviewed_by = $2, reviewed_at = $3 WHERE id = $4 AND status = $5 RETURNING "+deviceReadingColumns,
		ReadingRejected, body.RejectedBy, time.Now(), readingID, ReadingPending)
	reading, err := scanDeviceReading(row)
	if errors.Is(err, sql.ErrNoRows) {
		readingStateError(w, r.Context(), readingID)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reading)
}

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://sentinel:sentinel_dev_password@localhost:5432/sentinel?sslmode=disable"
	}

	var err error
	db, err = sql.Open("postgres", databaseURL)
	if err != nil {
		log.Fatalf("could not open the database: %v", err)
	}
	if err = db.Ping(); err != nil {
		log.Fatalf("could not reach the database: %v", err)
	}

	checkSeconds := 60
	if v := os.Getenv("OVERDUE_CHECK_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			log.Fatalf("OVERDUE_CHECK_SECONDS must be a positive number")
		}
		checkSeconds = n
	}
	startOverdueWorker(time.Duration(checkSeconds) * time.Second)

	http.HandleFunc("/api/health", healthHandler)
	http.HandleFunc("/api/patients", patientsHandler)
	http.HandleFunc("/api/patients/", patientsHandler)
	http.HandleFunc("POST /api/patients/{id}/observations", createObservationHandler)
	http.HandleFunc("GET /api/patients/{id}/observations", listObservationsHandler)
	http.HandleFunc("POST /api/patients/{id}/alerts", createAlertHandler)
	http.HandleFunc("GET /api/alerts", listAlertsHandler)
	http.HandleFunc("POST /api/alerts/{id}/acknowledge", acknowledgeAlertHandler)
	http.HandleFunc("POST /api/alerts/{id}/action", documentActionHandler)
	http.HandleFunc("POST /api/alerts/escalate-overdue", escalateOverdueHandler)
	http.HandleFunc("POST /api/alerts/raise-overdue", raiseOverdueAlertsHandler)
	http.HandleFunc("GET /api/monitoring", monitoringHandler)
	http.HandleFunc("POST /api/patients/{id}/device-readings", requireDevice(createDeviceReadingHandler))
	http.HandleFunc("GET /api/device-readings", listDeviceReadingsHandler)
	http.HandleFunc("POST /api/device-readings/{id}/confirm", confirmDeviceReadingHandler)
	http.HandleFunc("POST /api/device-readings/{id}/reject", rejectDeviceReadingHandler)

	log.Println("Project Sentinel server is running on port 8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
