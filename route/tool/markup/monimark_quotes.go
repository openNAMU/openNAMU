package markup

import "strings"

func monimark_five_quotes(data string) string {
	marker := strings.Repeat("'", 5)

	var builder strings.Builder
	for index := 0; index < len(data); index++ {
		if !strings.HasPrefix(data[index:], marker) {
			builder.WriteByte(data[index])
			continue
		}

		end := strings.Index(data[index+len(marker):], marker)
		if end <= 0 {
			builder.WriteString(marker)
			index += len(marker) - 1
			continue
		}

		inner := data[index+len(marker) : index+len(marker)+end]
		builder.WriteString("''' ''" + inner + "'' '''")
		index += len(marker) + end + len(marker) - 1
	}

	return builder.String()
}
