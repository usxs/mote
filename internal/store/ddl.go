package store

import "strings"

const mysqlTableSuffix = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"

// ddlColumn is one logical column rendered for SQLite and MySQL.
type ddlColumn struct {
	sqlite string
	mysql  string
}

// ddlTable describes a CREATE TABLE statement shared by both dialects.
// Dialect-specific table constraints and indexes stay explicit.
type ddlTable struct {
	name          string
	columns       []ddlColumn
	sqliteExtra   []string
	mysqlExtra    []string
	sqliteIndexes []string
}

// renderDDL renders the CREATE TABLE / CREATE INDEX statements for a dialect.
// The indentation arguments mirror the original hand-written SQL so callers
// keep byte-identical statements after deduplicating the dialect variants.
func renderDDL(dialect, sqliteIndent, mysqlIndent string, tables []ddlTable) []string {
	indent := sqliteIndent
	if dialect == "mysql" {
		indent = mysqlIndent
	}
	closeIndent := indent[:len(indent)-1]
	out := make([]string, 0, len(tables)*2)
	for _, table := range tables {
		defs := make([]string, 0, len(table.columns)+len(table.mysqlExtra)+len(table.sqliteExtra))
		for _, col := range table.columns {
			if dialect == "mysql" {
				defs = append(defs, col.mysql)
			} else {
				defs = append(defs, col.sqlite)
			}
		}
		suffix := ""
		if dialect == "mysql" {
			defs = append(defs, table.mysqlExtra...)
			suffix = mysqlTableSuffix
		} else {
			defs = append(defs, table.sqliteExtra...)
		}
		out = append(out, "CREATE TABLE IF NOT EXISTS "+table.name+" (\n"+indent+
			strings.Join(defs, ",\n"+indent)+"\n"+closeIndent+")"+suffix)
		if dialect != "mysql" {
			out = append(out, table.sqliteIndexes...)
		}
	}
	return out
}
