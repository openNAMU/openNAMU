package tool

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const file_blob_storage_setting = "file_storage"

const File_blob_chunk_size = 512 * 1024

var File_blob_err_too_large = fmt.Errorf("file blob is too large")
var File_blob_err_empty = fmt.Errorf("file blob is empty")

func Get_file_storage_type(db *sql.DB) string {
	data := ""
	if db != nil {
		Query_row_DB(
			db,
			"select data from other where name = ?",
			[]any{&data},
			file_blob_storage_setting,
		)
	}

	if strings.EqualFold(strings.TrimSpace(data), "db") {
		return "db"
	}

	return "local"
}

func File_blob_available(db *sql.DB) bool {
	return Get_file_storage_type(db) == "db"
}

func File_blob_put(runner DB_runner, doc_name string, reader io.Reader, max_bytes int64) (int64, error) {
	if runner == nil || doc_name == "" || reader == nil {
		return 0, fmt.Errorf("invalid file blob")
	}
	if max_bytes <= 0 {
		max_bytes = math.MaxInt64
	}

	hasher := sha256.New()
	buffer := make([]byte, File_blob_chunk_size)
	total := int64(0)
	chunk_index := 0
	last_chunk_no := ""

	for {
		read_size, read_err := io.ReadFull(reader, buffer)
		if read_size > 0 {
			total += int64(read_size)
			if total > max_bytes {
				return 0, File_blob_err_too_large
			}

			hasher.Write(buffer[:read_size])
			chunk_no := fmt.Sprintf("%08d", chunk_index)
			Exec_DB_internal(
				runner,
				"insert into file_blob (doc_name, chunk_no, data, blob_size, blob_etag) values (?, ?, ?, '', '')",
				doc_name,
				chunk_no,
				base64.StdEncoding.EncodeToString(buffer[:read_size]),
			)
			last_chunk_no = chunk_no
			chunk_index++
		}

		if read_err == io.EOF || read_err == io.ErrUnexpectedEOF {
			break
		}
		if read_err != nil {
			return 0, read_err
		}
	}

	if total == 0 {
		return 0, File_blob_err_empty
	}

	Exec_DB_internal(
		runner,
		"update file_blob set blob_size = ?, blob_etag = ? where doc_name = ? and chunk_no = ?",
		strconv.FormatInt(total, 10),
		hex.EncodeToString(hasher.Sum(nil)),
		doc_name,
		last_chunk_no,
	)

	return total, nil
}

func File_blob_exists(db *sql.DB, doc_name string) bool {
	if db == nil || doc_name == "" {
		return false
	}

	count := 0
	if !Query_row_DB(
		db,
		"select count(*) from file_blob where doc_name = ?",
		[]any{&count},
		doc_name,
	) {
		return false
	}

	return count > 0
}

func File_blob_delete(runner DB_runner, doc_name string) error {
	if runner == nil || doc_name == "" {
		return fmt.Errorf("invalid file blob")
	}

	Exec_DB_internal(runner, "delete from file_blob where doc_name = ?", doc_name)
	return nil
}

func File_blob_rename(runner DB_runner, old_doc_name string, new_doc_name string) error {
	if runner == nil || old_doc_name == "" || new_doc_name == "" {
		return fmt.Errorf("invalid file blob")
	}

	Exec_DB_internal(
		runner,
		"update file_blob set doc_name = ? where doc_name = ?",
		new_doc_name,
		old_doc_name,
	)
	return nil
}

type File_blob_reader struct {
	db           *sql.DB
	doc_name     string
	size         int64
	etag         string
	chunk_count  int
	offset       int64
	buffer       []byte
	buffer_index int
}

func File_blob_open(db *sql.DB, doc_name string) (*File_blob_reader, error) {
	if db == nil || doc_name == "" {
		return nil, fmt.Errorf("invalid file blob")
	}

	last_chunk_no := ""
	blob_size := ""
	blob_etag := ""
	exists := Query_row_DB(
		db,
		"select chunk_no, blob_size, blob_etag from file_blob where doc_name = ? order by chunk_no desc limit 1",
		[]any{&last_chunk_no, &blob_size, &blob_etag},
		doc_name,
	)
	if !exists {
		return nil, sql.ErrNoRows
	}

	last_index, err := strconv.Atoi(strings.TrimSpace(last_chunk_no))
	if err != nil || last_index < 0 {
		return nil, fmt.Errorf("invalid file blob")
	}

	size, err := strconv.ParseInt(strings.TrimSpace(blob_size), 10, 64)
	if err != nil || size <= 0 {
		return nil, fmt.Errorf("invalid file blob")
	}

	return &File_blob_reader{
		db:           db,
		doc_name:     doc_name,
		size:         size,
		etag:         blob_etag,
		chunk_count:  last_index + 1,
		buffer_index: -1,
	}, nil
}

func (reader *File_blob_reader) Size() int64 {
	return reader.size
}

func (reader *File_blob_reader) Etag() string {
	return reader.etag
}

func (reader *File_blob_reader) Close() error {
	reader.buffer = nil
	reader.buffer_index = -1
	return nil
}

func (reader *File_blob_reader) Read(target []byte) (int, error) {
	if len(target) == 0 {
		return 0, nil
	}
	if reader.offset >= reader.size {
		return 0, io.EOF
	}

	chunk_index := int(reader.offset / File_blob_chunk_size)
	if reader.buffer_index != chunk_index {
		if err := reader.Load_chunk(chunk_index); err != nil {
			return 0, err
		}
	}

	start := int(reader.offset % File_blob_chunk_size)
	if start >= len(reader.buffer) {
		return 0, io.EOF
	}

	read_size := copy(target, reader.buffer[start:])
	reader.offset += int64(read_size)
	return read_size, nil
}

func (reader *File_blob_reader) Seek(offset int64, whence int) (int64, error) {
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = reader.offset + offset
	case io.SeekEnd:
		target = reader.size + offset
	default:
		return 0, fmt.Errorf("invalid whence")
	}

	if target < 0 {
		return 0, fmt.Errorf("negative seek position")
	}

	reader.offset = target
	return target, nil
}

func (reader *File_blob_reader) Load_chunk(chunk_index int) error {
	if chunk_index < 0 || chunk_index >= reader.chunk_count {
		return fmt.Errorf("invalid file blob chunk")
	}

	encoded := ""
	exists := Query_row_DB(
		reader.db,
		"select data from file_blob where doc_name = ? and chunk_no = ?",
		[]any{&encoded},
		reader.doc_name,
		fmt.Sprintf("%08d", chunk_index),
	)
	if !exists {
		return sql.ErrNoRows
	}

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("invalid file blob chunk: %w", err)
	}

	reader.buffer = decoded
	reader.buffer_index = chunk_index
	return nil
}
