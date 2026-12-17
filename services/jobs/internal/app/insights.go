package app

import (
	"jobs/internal/data/repositories"
	"jobs/internal/tenancy"
)

// consistentScope is the tenant scope on read-only REPEATABLE READ transactions.
func consistentScope(db tenancy.TxStarter) repositories.Scope {
	return tenancy.Scope(db, tenantResolver())
}
