package orm

import "fmt"

// ValidateInsertRecord validates structural identifiers before parameterized inserts.
func ValidateInsertRecord(record DBRecord) error {
	if err := ValidateTableName(record.TableName); err != nil {
		return err
	}
	if len(record.Data) == 0 {
		return fmt.Errorf("insert record has no columns")
	}
	for column := range record.Data {
		if column == "" {
			return ErrInvalidFieldName
		}
		if err := ValidateFieldName(column); err != nil {
			return err
		}
	}
	return nil
}

// ValidateInsertBatch rejects mixed tables/column sets instead of silently inserting NULL.
func ValidateInsertBatch(records []DBRecord) error {
	for i, record := range records {
		if err := ValidateInsertRecord(record); err != nil {
			return err
		}
		if i == 0 {
			continue
		}
		if record.TableName != records[0].TableName || len(record.Data) != len(records[0].Data) {
			return fmt.Errorf("insert batch must share table and columns")
		}
		for column := range records[0].Data {
			if _, ok := record.Data[column]; !ok {
				return fmt.Errorf("insert batch must share table and columns")
			}
		}
	}
	return nil
}
