package notification

import "context"

const notificationListLimit = 50

type NotificationService struct {
	repo *NotificationRepo
}

func NewNotificationService(repo *NotificationRepo) *NotificationService {
	return &NotificationService{repo: repo}
}

func (s *NotificationService) List(ctx context.Context, recipientID int) (ListResponse, error) {
	items, err := s.repo.listByRecipient(ctx, recipientID, notificationListLimit)
	if err != nil {
		return ListResponse{}, err
	}
	return ListResponse{Notifications: items}, nil
}
