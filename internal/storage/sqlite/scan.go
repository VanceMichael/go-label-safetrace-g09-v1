package sqlite

import (
	"database/sql"
	"fmt"
	"time"
)

type Scanner interface{ Scan(dest ...any) error }

func ScanOrganization(row Scanner) (id, name, kind string, active bool, created time.Time, err error) {
	var activeInt int
	var createdText string
	err = row.Scan(&id, &name, &kind, &activeInt, &createdText)
	active = activeInt != 0
	created = TimeOrZero(createdText)
	return
}

func ScanUser(row Scanner) (id, organizationID, email, role string, active bool, created time.Time, err error) {
	var activeInt int
	var createdText string
	err = row.Scan(&id, &organizationID, &email, &role, &activeInt, &createdText)
	active = activeInt != 0
	created = TimeOrZero(createdText)
	return
}

func ScanIncident(row Scanner) (id, orgID, title, status, severity string, version int, opened, closed time.Time, err error) {
	var openedText string
	var closedText sql.NullString
	err = row.Scan(&id, &orgID, &title, &status, &severity, &version, &openedText, &closedText)
	opened = TimeOrZero(openedText)
	closed = TimeOrZero(StringOrEmpty(closedText))
	return
}

func ScanLot(row Scanner) (id, incidentID, externalRef, origin, status string, version int, created time.Time, err error) {
	var createdText string
	err = row.Scan(&id, &incidentID, &externalRef, &origin, &status, &version, &createdText)
	created = TimeOrZero(createdText)
	return
}

func ScanSample(row Scanner) (id, lotID, collectedBy, status, uri, digest string, version int, collected, sealed time.Time, err error) {
	var collectedText string
	var sealedText sql.NullString
	err = row.Scan(&id, &lotID, &collectedBy, &status, &uri, &digest, &version, &collectedText, &sealedText)
	collected = TimeOrZero(collectedText)
	sealed = TimeOrZero(StringOrEmpty(sealedText))
	return
}

func RequireRows(rows *sql.Rows) error {
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read rows: %w", err)
	}
	return nil
}
