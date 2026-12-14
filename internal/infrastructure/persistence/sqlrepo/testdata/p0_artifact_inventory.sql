SELECT
    COUNT(*) AS total,
    COUNT(CASE WHEN o.id IS NULL THEN 1 END) AS missing_order,
    COUNT(CASE WHEN TRIM(m.execution_id) = '' THEN 1 END) AS empty_execution,
    COUNT(CASE WHEN TRIM(m.execution_id) <> '' AND e.id IS NULL THEN 1 END) AS unmatched_execution,
    COUNT(CASE WHEN TRIM(m.checksum_type) = '' OR TRIM(m.checksum) = '' THEN 1 END) AS incomplete_checksum,
    COUNT(CASE WHEN TRIM(m.repository_id) = '' THEN 1 END) AS empty_repository
FROM release_order_artifact_metadata m
LEFT JOIN release_order o ON o.id = m.release_order_id
LEFT JOIN release_order_execution e ON e.id = m.execution_id AND e.release_order_id = m.release_order_id;
