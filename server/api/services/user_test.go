package services

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	cachemock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/hash"
	hashmock "github.com/shellhub-io/shellhub/pkg/hash/mocks"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUpdateUser(t *testing.T) {
	hashMock := hashmock.NewMockHasher(t)
	hash.Set(t, hashMock)

	type Expected struct {
		err error
	}

	storeMock := mocks.NewMockStore(t)

	cases := []struct {
		description   string
		req           *requests.UpdateUser
		requiredMocks func(context.Context)
		expected      Expected
	}{
		{
			description: "Fail when user is not found",
			req: &requests.UpdateUser{
				UserID:        "000000000000000000000000",
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "john.doe@test.com",
				RecoveryEmail: "recovery@test.com",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				err: NewErrUserNotFound("000000000000000000000000", nil),
			},
		},
		{
			description: "returns a store failure resolving the user as it is, not as not found",
			req: &requests.UpdateUser{
				UserID:        "000000000000000000000000",
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "john.doe@test.com",
				RecoveryEmail: "recovery@test.com",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(nil, store.ErrInternal).
					Once()
			},
			expected: Expected{
				err: store.ErrInternal,
			},
		},
		{
			description: "Fail when recovery email matches req's email case-insensitively",
			req: &requests.UpdateUser{
				UserID:        "000000000000000000000000",
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "john.doe@test.com",
				RecoveryEmail: "John.Doe@TEST.COM",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:            "000000000000000000000000",
							Name:          "James Smith",
							Username:      "james_smith",
							Email:         "james.smith@test.com",
							RecoveryEmail: "recover@test.com",
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				err: NewErrInvalidFields(ErrBadRequest, map[string]string{
					"email":          "must be different from the recovery email",
					"recovery_email": "must be different from the email",
				}),
			},
		},
		{
			description: "Fail when recovery email matches user's email case-insensitively",
			req: &requests.UpdateUser{
				UserID:        "000000000000000000000000",
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "john.doe@test.com",
				RecoveryEmail: "James.Smith@TEST.COM",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:            "000000000000000000000000",
							Name:          "James Smith",
							Username:      "james_smith",
							Email:         "james.smith@test.com",
							RecoveryEmail: "recover@test.com",
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				err: NewErrInvalidFields(ErrBadRequest, map[string]string{
					"email":          "must be different from the recovery email",
					"recovery_email": "must be different from the email",
				}),
			},
		},
		{
			description: "Fails when the current password doesn't match with user's password",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Name:            "John Doe",
				Username:        "john_doe",
				Email:           "john.doe@test.com",
				RecoveryEmail:   "recovery@test.com",
				Password:        "new-secret",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:            "000000000000000000000000",
							Name:          "James Smith",
							Username:      "james_smith",
							Email:         "james.smith@shellhub.io",
							RecoveryEmail: "recover@test.com",
							Password: models.UserPassword{
								Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
							},
						},
						nil,
					).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(false).
					Once()
			},
			expected: Expected{
				err: NewErrUserPasswordNotMatch(nil),
			},
		},
		{
			description: "Fail when could not update user",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Name:            "John Doe",
				Username:        "john_doe",
				Email:           "john.doe@test.com",
				RecoveryEmail:   "recovery@test.com",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password:      models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
				}
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", &models.UserChanges{
						Name:              new("John Doe"),
						Username:          new("john_doe"),
						Email:             new("john.doe@test.com"),
						EmailSelfAssigned: new(true),
						RecoveryEmail:     new("recovery@test.com"),
					}).
					Return(errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{
				err: NewErrUserUpdate(
					&models.User{
						ID:            "000000000000000000000000",
						Name:          "James Smith",
						Username:      "james_smith",
						Email:         "james.smith@shellhub.io",
						RecoveryEmail: "recover@test.com",
						Password:      models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
					},
					errors.New("error", "", 0),
				),
			},
		},
		{
			description: "Fail when UserUpdate returns duplicate email",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Name:            "John Doe",
				Username:        "john_doe",
				Email:           "john.doe@test.com",
				RecoveryEmail:   "recovery@test.com",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password:      models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
				}
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", &models.UserChanges{
						Name:              new("John Doe"),
						Username:          new("john_doe"),
						Email:             new("john.doe@test.com"),
						EmailSelfAssigned: new(true),
						RecoveryEmail:     new("recovery@test.com"),
					}).
					Return(stderrors.Join(store.ErrDuplicate, store.DuplicateFieldError{Field: "email"})).
					Once()
			},
			expected: Expected{
				err: NewErrUserDuplicated([]string{"email"}, stderrors.Join(store.ErrDuplicate, store.DuplicateFieldError{Field: "email"})),
			},
		},
		{
			description: "Fail when UserUpdate returns duplicate username",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Name:            "John Doe",
				Username:        "john_doe",
				Email:           "john.doe@test.com",
				RecoveryEmail:   "recovery@test.com",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password:      models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
				}
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", &models.UserChanges{
						Name:              new("John Doe"),
						Username:          new("john_doe"),
						Email:             new("john.doe@test.com"),
						EmailSelfAssigned: new(true),
						RecoveryEmail:     new("recovery@test.com"),
					}).
					Return(stderrors.Join(store.ErrDuplicate, store.DuplicateFieldError{Field: "username"})).
					Once()
			},
			expected: Expected{
				err: NewErrUserDuplicated([]string{"username"}, stderrors.Join(store.ErrDuplicate, store.DuplicateFieldError{Field: "username"})),
			},
		},
		{
			description: "Fail when UserUpdate returns unhandled duplicate (no field info)",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Name:            "John Doe",
				Username:        "john_doe",
				Email:           "john.doe@test.com",
				RecoveryEmail:   "recovery@test.com",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password:      models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
				}
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", &models.UserChanges{
						Name:              new("John Doe"),
						Username:          new("john_doe"),
						Email:             new("john.doe@test.com"),
						EmailSelfAssigned: new(true),
						RecoveryEmail:     new("recovery@test.com"),
					}).
					Return(store.ErrDuplicate).
					Once()
			},
			expected: Expected{
				err: NewErrUserDuplicated([]string{}, store.ErrDuplicate),
			},
		},
		{
			description: "Succeeds when only password fields are submitted",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Password:        "new-secret",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
				}

				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				hashMock.
					On("Do", "new-secret").
					Return("$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yv", nil).
					Once()

				storeMock.
					On("UserUpdateRevokingTokens", ctx, "000000000000000000000000", &models.UserChanges{
						PasswordHash: new("$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yv"),
					}).
					Return(nil).
					Once()
			},
			expected: Expected{
				err: nil,
			},
		},
		{
			description: "Fails when the new password cannot be saved",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Password:        "new-secret",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
				}

				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				hashMock.
					On("Do", "new-secret").
					Return("$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yv", nil).
					Once()

				storeMock.
					On("UserUpdateRevokingTokens", ctx, "000000000000000000000000", &models.UserChanges{
						PasswordHash: new("$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yv"),
					}).
					Return(errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{
				err: NewErrUserUpdate(&models.User{ID: "000000000000000000000000", Name: "James Smith", Username: "james_smith", Email: "james.smith@shellhub.io", RecoveryEmail: "recover@test.com", Password: models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"}}, errors.New("error", "", 0)),
			},
		},
		{
			description: "Fails when the new password cannot be hashed, saving nothing",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Password:        "new-secret",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID: "000000000000000000000000",
							Password: models.UserPassword{
								Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
							},
						},
						nil,
					).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				hashMock.
					On("Do", "new-secret").
					Return("", errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{
				err: errors.New("error", "", 0),
			},
		},
		{
			description: "Fails to change the email when the current password does not match, saving nothing",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Email:           "john.doe@test.com",
				CurrentPassword: "wrong",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:       "000000000000000000000000",
						Email:    "james.smith@shellhub.io",
						Password: models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
					}, nil).
					Once()
				hashMock.
					On("CompareWith", "wrong", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(false).
					Once()
			},
			expected: Expected{
				err: NewErrUserPasswordNotMatch(nil),
			},
		},
		{
			description: "Fails to change the email without the current password, saving nothing",
			req: &requests.UpdateUser{
				UserID: "000000000000000000000000",
				Email:  "john.doe@test.com",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:       "000000000000000000000000",
						Email:    "james.smith@shellhub.io",
						Password: models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
					}, nil).
					Once()
			},
			expected: Expected{
				err: NewErrUserPasswordNotMatch(nil),
			},
		},
		{
			description: "Fails to change the recovery email without the current password, saving nothing",
			req: &requests.UpdateUser{
				UserID:        "000000000000000000000000",
				RecoveryEmail: "recovery@test.com",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:    "000000000000000000000000",
						Email: "james.smith@shellhub.io", RecoveryEmail: "recover@test.com",
						Password: models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
					}, nil).
					Once()
			},
			expected: Expected{
				err: NewErrUserPasswordNotMatch(nil),
			},
		},
		{
			description: "Saves a name change and an unchanged email without the current password",
			req: &requests.UpdateUser{
				UserID: "000000000000000000000000",
				Name:   "John Doe",
				Email:  "James.Smith@Shellhub.io",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:   "000000000000000000000000",
						Name: "James Smith", Email: "james.smith@shellhub.io",
					}, nil).
					Once()
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", &models.UserChanges{Name: new("John Doe")}).
					Return(nil).
					Once()
			},
			expected: Expected{
				err: nil,
			},
		},
		{
			description: "Success to update user",
			req: &requests.UpdateUser{
				UserID:          "000000000000000000000000",
				Name:            "John Doe",
				Username:        "john_doe",
				Email:           "john.doe@test.com",
				RecoveryEmail:   "recovery@test.com",
				CurrentPassword: "secret",
			},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:            "000000000000000000000000",
					Name:          "James Smith",
					Username:      "james_smith",
					Email:         "james.smith@shellhub.io",
					RecoveryEmail: "recover@test.com",
					Password:      models.UserPassword{Hash: "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"},
				}
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosVVVV2uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", &models.UserChanges{
						Name:              new("John Doe"),
						Username:          new("john_doe"),
						Email:             new("john.doe@test.com"),
						EmailSelfAssigned: new(true),
						RecoveryEmail:     new("recovery@test.com"),
					}).
					Return(nil).
					Once()
			},
			expected: Expected{
				err: nil,
			},
		},
	}

	service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			err := service.UpdateUser(ctx, tc.req)
			assert.Equal(t, tc.expected, Expected{err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestRevokeUserTokens(t *testing.T) {
	const userID = "65fde3a72c4c7507c7f53c43"

	cases := []struct {
		description   string
		requiredMocks func(context.Context, *mocks.MockStore)
		expected      error
	}{
		{
			description: "fails when the user does not exist",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserRevokeTokens", ctx, userID).Return(store.ErrNoDocuments).Once()
			},
			expected: NewErrUserNotFound(userID, store.ErrNoDocuments),
		},
		{
			description: "fails when the tokens cannot be revoked",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserRevokeTokens", ctx, userID).Return(errors.New("error", "", 0)).Once()
			},
			expected: NewErrUserUpdate(&models.User{ID: userID}, errors.New("error", "", 0)),
		},
		{
			description: "succeeds",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserRevokeTokens", ctx, userID).Return(nil).Once()
			},
			expected: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			storeMock := mocks.NewMockStore(t)
			tc.requiredMocks(ctx, storeMock)

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())
			assert.Equal(t, tc.expected, service.RevokeUserTokens(ctx, userID))
		})
	}
}

func TestRecordOnboardingSurvey(t *testing.T) {
	const userID = "65fde3a72c4c7507c7f53c43"

	req := &requests.RecordOnboardingSurvey{UserID: userID, Outcome: models.UserOnboardingSurveySkipped}

	cases := []struct {
		description   string
		requiredMocks func(context.Context, *mocks.MockStore)
		expected      error
	}{
		{
			description: "fails when the user does not exist",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserUpdateOnboardingSurvey", ctx, userID, models.UserOnboardingSurveySkipped).Return(store.ErrNoDocuments).Once()
			},
			expected: NewErrUserNotFound(userID, store.ErrNoDocuments),
		},
		{
			description: "fails when the outcome cannot be saved",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserUpdateOnboardingSurvey", ctx, userID, models.UserOnboardingSurveySkipped).Return(errors.New("error", "", 0)).Once()
			},
			expected: NewErrUserUpdate(&models.User{ID: userID}, errors.New("error", "", 0)),
		},
		{
			description: "succeeds",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserUpdateOnboardingSurvey", ctx, userID, models.UserOnboardingSurveySkipped).Return(nil).Once()
			},
			expected: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			storeMock := mocks.NewMockStore(t)
			tc.requiredMocks(ctx, storeMock)

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())
			assert.Equal(t, tc.expected, service.RecordOnboardingSurvey(ctx, req))
		})
	}
}

func TestDeleteUser(t *testing.T) {
	const userID = "000000000000000000000000"
	user := &models.User{ID: userID}
	inTransaction := func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }

	t.Run("refuses a user who owns a namespace", func(t *testing.T) {
		ctx := context.Background()
		storeMock := mocks.NewMockStore(t)
		storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).Return(inTransaction).Once()
		storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
		storeMock.On("UserGetInfo", ctx, userID).Return(&models.UserInfo{OwnedNamespaces: []models.Namespace{{TenantID: "owned"}}}, nil).Once()

		err := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache()).DeleteUser(ctx, userID)
		require.ErrorIs(t, err, ErrUserOwnsNamespace)
	})

	t.Run("reports a missing user as not found", func(t *testing.T) {
		ctx := context.Background()
		storeMock := mocks.NewMockStore(t)
		storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).Return(inTransaction).Once()
		storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(nil, store.ErrNoDocuments).Once()

		err := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache()).DeleteUser(ctx, userID)
		require.ErrorIs(t, err, ErrUserNotFound)
	})

	t.Run("returns a store failure resolving the user as it is, not as not found", func(t *testing.T) {
		ctx := context.Background()
		storeMock := mocks.NewMockStore(t)
		storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).Return(inTransaction).Once()
		storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(nil, store.ErrInternal).Once()

		err := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache()).DeleteUser(ctx, userID)
		require.ErrorIs(t, err, store.ErrInternal)
		require.NotErrorIs(t, err, ErrUserNotFound)
	})

	t.Run("leaves every namespace, deletes the user, then uncaches its tokens", func(t *testing.T) {
		ctx := context.Background()
		storeMock := mocks.NewMockStore(t)
		cacheMock := cachemock.NewMockCache(t)
		storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).Return(inTransaction).Once()
		storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
		storeMock.On("UserGetInfo", ctx, userID).Return(&models.UserInfo{AssociatedNamespaces: []models.Namespace{{TenantID: "a"}, {TenantID: "b"}}}, nil).Once()
		for _, tenant := range []string{"a", "b"} {
			storeMock.
				On("NamespaceDepartMember", ctx, scope.MustBounded(tenant), userID, store.MemberDeparture{}).
				Return(&models.MemberDeparted{TenantID: tenant, MemberID: userID}, nil).
				Once()
		}
		deleted := storeMock.On("UserDelete", ctx, user).Return(nil).Once()
		cacheMock.On("Delete", ctx, "token_a"+userID).Return(nil).Once().NotBefore(deleted)
		cacheMock.On("Delete", ctx, "token_b"+userID).Return(nil).Once().NotBefore(deleted)

		require.NoError(t, NewService(store.Store(storeMock), privateKey, publicKey, cacheMock).DeleteUser(ctx, userID))
	})
}

func TestUpdateUser_recoveryEmailOfAccountWithoutPassword(t *testing.T) {
	now := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	passwordless := func(lastLogin time.Time) *models.User {
		return &models.User{
			ID:     "000000000000000000000000",
			Origin: models.UserOriginExternal,
			Name:   "John Doe", Username: "", Email: "john.doe@test.com",
			LastLogin: lastLogin,
		}
	}

	cases := []struct {
		description string
		user        *models.User
		req         *requests.UpdateUser
		saved       bool
		err         error
	}{
		{
			description: "sets the recovery email without a password right after signing in",
			user:        passwordless(now.Add(-FreshSignInWindow)),
			req:         &requests.UpdateUser{UserID: "000000000000000000000000", RecoveryEmail: "recovery@test.com"},
			saved:       true,
		},
		{
			description: "asks for the password once the sign-in is no longer fresh",
			user:        passwordless(now.Add(-FreshSignInWindow - time.Second)),
			req:         &requests.UpdateUser{UserID: "000000000000000000000000", RecoveryEmail: "recovery@test.com"},
			err:         NewErrUserPasswordNotMatch(nil),
		},
		{
			description: "asks a SAML account for the password it does not have, however fresh the sign-in",
			user: func() *models.User {
				u := passwordless(now)
				u.Origin = models.UserOriginSAML

				return u
			}(),
			req: &requests.UpdateUser{UserID: "000000000000000000000000", RecoveryEmail: "recovery@test.com"},
			err: NewErrUserPasswordNotMatch(nil),
		},
		{
			description: "asks for the password to change the email, however fresh the sign-in",
			user:        passwordless(now),
			req:         &requests.UpdateUser{UserID: "000000000000000000000000", Email: "other@test.com"},
			err:         NewErrUserPasswordNotMatch(nil),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			storeMock := mocks.NewMockStore(t)
			storeMock.On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").Return(tc.user, nil).Once()

			if tc.saved {
				storeMock.
					On("UserUpdate", ctx, "000000000000000000000000", mock.MatchedBy(func(changes *models.UserChanges) bool {
						return changes.RecoveryEmail != nil && *changes.RecoveryEmail == "recovery@test.com"
					})).
					Return(nil).
					Once()
			}

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clock.NewFixed(now)))

			require.Equal(t, tc.err, service.UpdateUser(ctx, tc.req))
		})
	}
}
