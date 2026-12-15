package route

import (
	"strconv"
	"strings"

	"opennamu/route/tool"
)

// Api_point_give_data는 포인트 지급 결과 데이터다.
type Api_point_give_data struct {
	User_name string `json:"user_name"`
	Point     int    `json:"point"`
}

// Api_point_give_result는 포인트 지급 결과다.
type Api_point_give_result struct {
	Response tool.Api_status     `json:"response"`
	Data     Api_point_give_data `json:"data"`
}

func Api_point_give_post(config tool.Config, user_name string, amount string) (Api_point_give_result, *tool.Api_error) {
	db := tool.DB_connect()
	defer tool.DB_close(db)

	return_data := Api_point_give_result{}
	if !tool.Check_permission(db, "admin", config.IP) {
		return return_data, tool.Api_error_require_auth("")
	}

	user_name = strings.TrimSpace(user_name)
	point_amount, err := strconv.Atoi(strings.TrimSpace(amount))
	if user_name == "" || err != nil || point_amount == 0 {
		return return_data, tool.Api_error_general("invalid data")
	}

	existing_id := ""
	if !tool.QueryRow_DB(db, "select id from user_set where id = ? and name = 'pw' limit 1", []any{&existing_id}, user_name) {
		return return_data, tool.Api_error_general("user not found")
	}

	tool.Change_user_point(db, user_name, point_amount)
	// Set_user_point clamps negative balances to zero, so read the stored value
	// instead of the raw sum returned by Change_user_point.
	new_point := tool.Get_user_point(db, user_name)
	return_data.Response = tool.Api_status_ok
	return_data.Data = Api_point_give_data{User_name: user_name, Point: new_point}

	return return_data, nil
}
