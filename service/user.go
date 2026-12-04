package service

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/dto"
	"github.com/touwaeriol/newapi-keyload/model"
	"gorm.io/gorm"
)

var (
	ErrLoginFailed     = errors.New("用户名或密码错误")
	ErrLoginLocked     = errors.New("登录失败次数过多，请稍后再试")
	ErrInvalidRole     = errors.New("角色只能是供应商（1）或管理员（10）")
	ErrInvalidUsername = errors.New("用户名需为 1 到 20 个字符，不能包含空白")
	ErrOperateSelf     = errors.New("不能对自己执行这个操作")
	ErrUnknownAction   = errors.New("不支持的操作")
)

// dummyPasswordHash keeps the response time of an unknown username close to a wrong password.
var dummyPasswordHash, _ = common.Password2Hash("keydispatch-dummy-password")

// AuthenticatePassword checks username + password. Unknown users, wrong passwords and disabled
// users all return ErrLoginFailed / ErrUserDisabled without revealing which usernames exist.
func AuthenticatePassword(username string, password string) (*model.User, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, ErrLoginFailed
	}
	user, err := model.GetUserByUsername(username)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			common.ValidatePasswordAndHash(password, dummyPasswordHash)
			return nil, ErrLoginFailed
		}
		return nil, err
	}
	if !common.ValidatePasswordAndHash(password, user.Password) {
		return nil, ErrLoginFailed
	}
	if user.Status != constant.StatusEnabled {
		return nil, ErrUserDisabled
	}
	if err := model.DB.Model(user).Update("last_login_at", time.Now().Unix()).Error; err != nil {
		common.SysError("failed to record last login: " + err.Error())
	}
	return user, nil
}

// EnsureInitialAdmin creates the first admin from INITIAL_ADMIN_USERNAME / INITIAL_ADMIN_PASSWORD
// when the platform has no admin yet. It is idempotent: once any admin exists it does nothing,
// so the variables can stay set across restarts. There is no built-in default password.
func EnsureInitialAdmin(username string, password string) error {
	var adminCount int64
	if err := model.DB.Model(&model.User{}).Where("role >= ?", constant.RoleAdmin).Count(&adminCount).Error; err != nil {
		return err
	}
	if adminCount > 0 {
		return nil
	}
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		common.SysError("no admin account exists: set INITIAL_ADMIN_USERNAME and INITIAL_ADMIN_PASSWORD and restart to create one")
		return nil
	}
	if err := validateUsername(username); err != nil {
		return fmt.Errorf("INITIAL_ADMIN_USERNAME: %w", err)
	}
	if err := common.ValidatePassword(password); err != nil {
		return fmt.Errorf("INITIAL_ADMIN_PASSWORD: %w", err)
	}
	exists, err := model.UsernameExists(username, 0)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("INITIAL_ADMIN_USERNAME %q is already used by a non-admin account", username)
	}
	user := &model.User{
		Username:    username,
		DisplayName: username,
		Role:        constant.RoleAdmin,
		Status:      constant.StatusEnabled,
	}
	if err := model.CreateUser(user, password); err != nil {
		if errors.Is(err, model.ErrUsernameTaken) {
			return nil // another instance created it concurrently
		}
		return err
	}
	common.SysLogf("initial admin %q created", username)
	return nil
}

func validateUsername(username string) error {
	if username == "" || utf8.RuneCountInString(username) > 20 || strings.ContainsAny(username, " \t\r\n") {
		return ErrInvalidUsername
	}
	return nil
}

func validateRole(role int) error {
	if role != constant.RoleSupplier && role != constant.RoleAdmin {
		return ErrInvalidRole
	}
	return nil
}

func ToUserView(user *model.User) dto.UserView {
	return dto.UserView{
		Id:          user.Id,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Email:       user.Email,
		Role:        user.Role,
		Status:      user.Status,
		Remark:      user.Remark,
		Group:       "default",
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.CreatedAt,
		LastLoginAt: user.LastLoginAt,
	}
}

// ToSelfView builds the logged-in user payload. permissions.admin_permissions grants the channel
// page actions new-api's frontend checks; channel data is still filtered by owner on the server.
func ToSelfView(user *model.User) dto.SelfView {
	channelActions := map[string]bool{"read": true, "operate": true, "write": true, "sensitive_write": true, "secret_view": false}
	return dto.SelfView{
		UserView: ToUserView(user),
		Setting:  user.Setting,
		Permissions: map[string]any{
			"sidebar_settings":  false,
			"admin_permissions": map[string]any{"channel": channelActions},
		},
	}
}

// UpdateOwnProfile changes the logged-in user's display name.
func UpdateOwnProfile(userId int, displayName string) error {
	displayName = strings.TrimSpace(displayName)
	if utf8.RuneCountInString(displayName) > 20 {
		return errors.New("显示名称最多 20 个字符")
	}
	return model.DB.Model(&model.User{}).Where("id = ?", userId).Update("display_name", displayName).Error
}

// UserListQuery filters the admin user list.
type UserListQuery struct {
	Keyword   string
	Role      int
	Status    int
	SortBy    string
	SortOrder string
	Page      int
	PageSize  int
}

func ListUsers(query UserListQuery) (*dto.PageData[dto.UserView], error) {
	db := model.DB.Model(&model.User{})
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		like := "%" + escapeLike(keyword) + "%"
		db = db.Where("username ILIKE ? OR display_name ILIKE ? OR email ILIKE ? OR CAST(id AS TEXT) = ?", like, like, like, keyword)
	}
	if query.Role > 0 {
		if model.IsAdminRole(query.Role) {
			db = db.Where("role >= ?", constant.RoleAdmin)
		} else {
			db = db.Where("role = ?", query.Role)
		}
	}
	if query.Status > 0 {
		db = db.Where("status = ?", query.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}
	sortColumn := map[string]string{"id": "id", "username": "username", "created_at": "created_at", "last_login_at": "last_login_at"}[query.SortBy]
	if sortColumn == "" {
		sortColumn = "id"
	}
	order := "DESC"
	if strings.EqualFold(query.SortOrder, "asc") {
		order = "ASC"
	}
	var users []model.User
	if err := db.Order(sortColumn + " " + order).Offset((query.Page - 1) * query.PageSize).Limit(query.PageSize).Find(&users).Error; err != nil {
		return nil, err
	}
	items := make([]dto.UserView, 0, len(users))
	for i := range users {
		items = append(items, ToUserView(&users[i]))
	}
	return &dto.PageData[dto.UserView]{Items: items, Total: total, Page: query.Page, PageSize: query.PageSize}, nil
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// CreateUserByAdmin creates a supplier or admin account (the only way accounts are created).
func CreateUserByAdmin(req dto.UserRequest) (*model.User, error) {
	username := strings.TrimSpace(req.Username)
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if err := common.ValidatePassword(req.Password); err != nil {
		return nil, err
	}
	role := constant.RoleSupplier
	if req.Role != nil {
		role = *req.Role
	}
	if err := validateRole(role); err != nil {
		return nil, err
	}
	exists, err := model.UsernameExists(username, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, model.ErrUsernameTaken
	}
	user := &model.User{Username: username, DisplayName: username, Role: role, Status: constant.StatusEnabled}
	if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) != "" {
		user.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Remark != nil {
		user.Remark = strings.TrimSpace(*req.Remark)
	}
	if req.Email != nil {
		user.Email = strings.TrimSpace(*req.Email)
	}
	if err := model.CreateUser(user, req.Password); err != nil {
		return nil, err
	}
	return user, nil
}

// UpdateUserByAdmin edits a user. Setting a new password signs the user out everywhere; a role
// change needs no sign-out because roles are read from the database on every request.
func UpdateUserByAdmin(operatorId int, req dto.UserRequest) (*model.User, error) {
	user, err := model.GetUserById(req.Id)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	if username := strings.TrimSpace(req.Username); username != "" && username != user.Username {
		if err := validateUsername(username); err != nil {
			return nil, err
		}
		exists, err := model.UsernameExists(username, user.Id)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, model.ErrUsernameTaken
		}
		updates["username"] = username
	}
	if req.DisplayName != nil {
		updates["display_name"] = strings.TrimSpace(*req.DisplayName)
	}
	if req.Remark != nil {
		updates["remark"] = strings.TrimSpace(*req.Remark)
	}
	if req.Email != nil {
		updates["email"] = strings.TrimSpace(*req.Email)
	}
	role := user.Role
	if req.Role != nil && *req.Role != user.Role {
		if err := validateRole(*req.Role); err != nil {
			return nil, err
		}
		if user.Id == operatorId {
			return nil, ErrOperateSelf
		}
		role = *req.Role
		updates["role"] = role
	}
	if req.Password != "" {
		if err := common.ValidatePassword(req.Password); err != nil {
			return nil, err
		}
		hashed, err := common.Password2Hash(req.Password)
		if err != nil {
			return nil, err
		}
		updates["password"] = hashed
		updates["auth_version"] = gorm.Expr("auth_version + 1")
	}
	if len(updates) == 0 {
		return user, nil
	}
	keepsAdmin := model.IsAdminRole(role) || user.Status != constant.StatusEnabled
	if err := model.UpdateUserGuarded(user.Id, keepsAdmin, updates); err != nil {
		return nil, err
	}
	if req.Password != "" {
		if err := model.RevokeUserSessions(model.DB, user.Id, ""); err != nil {
			return nil, err
		}
	}
	return model.GetUserById(user.Id)
}

// DeleteUserByAdmin refuses to delete yourself, the last enabled admin, or a user that still owns
// channels (their channels must be deleted first so remote sites are cleaned up).
func DeleteUserByAdmin(operatorId int, userId int) error {
	if userId == operatorId {
		return ErrOperateSelf
	}
	if _, err := model.GetUserById(userId); err != nil {
		return err
	}
	channelCount, err := model.CountUserChannels(userId)
	if err != nil {
		return err
	}
	if channelCount > 0 {
		return fmt.Errorf("该用户名下还有 %d 个渠道，不能删除；请先删除这些渠道（会同步删除远程站点上的渠道）后再删除用户", channelCount)
	}
	return model.DeleteUserGuarded(userId)
}

// ManageUser runs one user management action: enable, disable, promote (→ admin),
// demote (→ supplier) or delete.
func ManageUser(operatorId int, userId int, action string) (*model.User, error) {
	if action == "delete" {
		return nil, DeleteUserByAdmin(operatorId, userId)
	}
	user, err := model.GetUserById(userId)
	if err != nil {
		return nil, err
	}
	if user.Id == operatorId && action != "enable" && action != "promote" {
		return nil, ErrOperateSelf
	}
	var updates map[string]any
	keepsAdmin := true
	switch action {
	case "enable":
		updates = map[string]any{"status": constant.StatusEnabled}
	case "disable":
		updates = map[string]any{"status": constant.StatusDisabled, "auth_version": gorm.Expr("auth_version + 1")}
		keepsAdmin = false
	case "promote":
		updates = map[string]any{"role": constant.RoleAdmin}
	case "demote":
		updates = map[string]any{"role": constant.RoleSupplier}
		keepsAdmin = false
	default:
		return nil, ErrUnknownAction
	}
	if err := model.UpdateUserGuarded(user.Id, keepsAdmin, updates); err != nil {
		return nil, err
	}
	if action == "disable" {
		if err := model.RevokeUserSessions(model.DB, user.Id, ""); err != nil {
			return nil, err
		}
	}
	return model.GetUserById(user.Id)
}
