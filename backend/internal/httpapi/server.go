package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"eventbooking/internal/config"
	"eventbooking/internal/domain"
	"eventbooking/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Service interface {
	Register(ctx context.Context, name, email, password string) (domain.User, error)
	Login(ctx context.Context, email, password string) (string, domain.User, error)
	ParseToken(tokenString string) (uuid.UUID, string, error)
	Me(ctx context.Context, userID uuid.UUID) (domain.User, error)
	CreateEvent(ctx context.Context, input service.EventInput) (domain.Event, error)
	ListUpcoming(ctx context.Context) ([]domain.Event, error)
	SearchEvents(ctx context.Context, query domain.EventQuery) ([]domain.Event, error)
	UpdateEvent(ctx context.Context, id uuid.UUID, input service.EventInput) (domain.Event, error)
	DeleteEvent(ctx context.Context, id uuid.UUID) error
	AddSeats(ctx context.Context, id uuid.UUID, seats int) (domain.Event, error)
	Book(ctx context.Context, userID, eventID uuid.UUID, tickets int) (domain.Booking, error)
	ListMyBookings(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error)
	CancelBooking(ctx context.Context, userID, bookingID uuid.UUID) (domain.Booking, error)
}

type Server struct {
	svc          Service
	cookieSecure bool
}

func New(svc Service, cfg config.Config) *gin.Engine {
	server := &Server{svc: svc, cookieSecure: cfg.CookieSecure}
	router := gin.Default()

	api := router.Group("/api")
	api.POST("/auth/register", server.register)
	api.POST("/auth/login", server.login)
	api.POST("/auth/logout", server.logout)
	api.GET("/auth/me", server.requireAuth(), server.me)

	protected := api.Group("")
	protected.Use(server.requireAuth())
	protected.GET("/events", server.listEvents)
	protected.GET("/events/search", server.searchEvents)
	protected.POST("/events", server.requireAdmin(), server.createEvent)
	protected.PUT("/events/:id", server.requireAdmin(), server.updateEvent)
	protected.DELETE("/events/:id", server.requireAdmin(), server.deleteEvent)
	protected.POST("/events/:id/add-seats", server.requireAdmin(), server.addSeats)
	protected.POST("/events/:id/book", server.book)
	protected.GET("/bookings/me", server.myBookings)
	protected.POST("/bookings/:id/cancel", server.cancelBooking)

	return router
}

type userResponse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type eventResponse struct {
	ID             string      `json:"id"`
	EventCode      string      `json:"event_code"`
	Name           string      `json:"name"`
	Venue          string      `json:"venue"`
	Category       string      `json:"category"`
	StartsAt       string      `json:"starts_at"`
	TicketPrice    json.Number `json:"ticket_price"`
	SeatsAvailable int         `json:"seats_available"`
}

type bookingResponse struct {
	ID         string      `json:"id"`
	EventID    string      `json:"event_id"`
	EventName  string      `json:"event_name"`
	Tickets    int         `json:"tickets"`
	TotalPrice json.Number `json:"total_price"`
	BookedAt   string      `json:"booked_at"`
	Status     string      `json:"status"`
	StartsAt   string      `json:"starts_at"`
}

func toUser(user domain.User) userResponse {
	return userResponse{ID: user.ID.String(), Name: user.Name, Email: user.Email, Role: user.Role}
}

func dollars(cents int) json.Number {
	return json.Number(fmt.Sprintf("%d.%02d", cents/100, cents%100))
}

func toEvent(event domain.Event) eventResponse {
	return eventResponse{
		ID:             event.ID.String(),
		EventCode:      event.EventCode,
		Name:           event.Name,
		Venue:          event.Venue,
		Category:       event.Category,
		StartsAt:       event.StartsAt.UTC().Format(time.RFC3339),
		TicketPrice:    dollars(event.TicketPriceCents),
		SeatsAvailable: event.SeatsAvailable,
	}
}

func toBooking(booking domain.Booking) bookingResponse {
	return bookingResponse{
		ID:         booking.ID.String(),
		EventID:    booking.EventID.String(),
		EventName:  booking.EventName,
		Tickets:    booking.Tickets,
		TotalPrice: dollars(booking.TotalPriceCents),
		BookedAt:   booking.BookedAt.UTC().Format(time.RFC3339),
		Status:     booking.Status,
		StartsAt:   booking.StartsAt.UTC().Format(time.RFC3339),
	}
}

func writeError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
}

func mapError(c *gin.Context, err error) {
	var validation service.ValidationError
	switch {
	case errors.As(err, &validation):
		writeError(c, http.StatusBadRequest, validation.Message)
	case errors.Is(err, domain.ErrDuplicateEmail):
		writeError(c, http.StatusConflict, "email already registered")
	case errors.Is(err, service.ErrInvalidCredentials):
		writeError(c, http.StatusUnauthorized, "invalid email or password")
	case errors.Is(err, service.ErrNotAuthenticated):
		writeError(c, http.StatusUnauthorized, "not authenticated")
	case errors.Is(err, domain.ErrDuplicateEventCode):
		writeError(c, http.StatusConflict, "event code already exists")
	case errors.Is(err, service.ErrEventNotFound):
		writeError(c, http.StatusNotFound, "event not found")
	case errors.Is(err, service.ErrBookingNotFound):
		writeError(c, http.StatusNotFound, "booking not found")
	case errors.Is(err, domain.ErrEventHasBookings):
		writeError(c, http.StatusConflict, "event has bookings")
	case errors.Is(err, domain.ErrNotEnoughSeats):
		writeError(c, http.StatusBadRequest, "not enough seats available")
	case errors.Is(err, domain.ErrEventStarted):
		writeError(c, http.StatusBadRequest, "event has already started")
	case errors.Is(err, domain.ErrAlreadyCancelled):
		writeError(c, http.StatusBadRequest, "booking is already cancelled")
	case errors.Is(err, service.ErrNotOwner):
		writeError(c, http.StatusForbidden, "you can only cancel your own booking")
	default:
		writeError(c, http.StatusInternalServerError, "internal server error")
	}
}

func (s *Server) register(c *gin.Context) {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	user, err := s.svc.Register(c.Request.Context(), body.Name, body.Email, body.Password)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toUser(user))
}

func (s *Server) login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	token, user, err := s.svc.Login(c.Request.Context(), body.Email, body.Password)
	if err != nil {
		mapError(c, err)
		return
	}
	s.setAuthCookie(c, token, 86400)
	c.JSON(http.StatusOK, toUser(user))
}

func (s *Server) logout(c *gin.Context) {
	s.setAuthCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	user, err := s.svc.Me(c.Request.Context(), currentUserID(c))
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, toUser(user))
}

type eventBody struct {
	EventCode      string       `json:"event_code"`
	Name           string       `json:"name"`
	Venue          string       `json:"venue"`
	Category       string       `json:"category"`
	StartsAt       string       `json:"starts_at"`
	TicketPrice    *json.Number `json:"ticket_price"`
	SeatsAvailable json.Number  `json:"seats_available"`
}

func parseWhole(n json.Number) (int, bool) {
	raw := n.String()
	if raw == "" || strings.ContainsAny(raw, ".eE") {
		return 0, false
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value > math.MaxInt || value < math.MinInt {
		return 0, false
	}
	return int(value), true
}

func parseEventBody(body eventBody) (service.EventInput, error) {
	if strings.TrimSpace(body.EventCode) == "" {
		return service.EventInput{}, service.ValidationError{Message: "event_code is required"}
	}
	if strings.TrimSpace(body.Name) == "" {
		return service.EventInput{}, service.ValidationError{Message: "name is required"}
	}
	if strings.TrimSpace(body.Venue) == "" {
		return service.EventInput{}, service.ValidationError{Message: "venue is required"}
	}
	if strings.TrimSpace(body.Category) == "" {
		return service.EventInput{}, service.ValidationError{Message: "category is required"}
	}
	switch strings.TrimSpace(body.Category) {
	case "concert", "conference", "sports", "theatre":
	default:
		return service.EventInput{}, service.ValidationError{Message: "category must be concert, conference, sports, or theatre"}
	}
	if strings.TrimSpace(body.StartsAt) == "" {
		return service.EventInput{}, service.ValidationError{Message: "starts_at is required"}
	}
	startsAt, err := time.Parse(time.RFC3339, body.StartsAt)
	if err != nil {
		return service.EventInput{}, service.ValidationError{Message: "starts_at must be RFC3339"}
	}
	if body.TicketPrice == nil || body.TicketPrice.String() == "" {
		return service.EventInput{}, service.ValidationError{Message: "ticket_price is required"}
	}
	price, err := body.TicketPrice.Float64()
	if err != nil {
		return service.EventInput{}, service.ValidationError{Message: "ticket_price must be a non-negative number"}
	}
	if price < 0 {
		return service.EventInput{}, service.ValidationError{Message: "ticket_price must be a non-negative number"}
	}
	seats, ok := parseWhole(body.SeatsAvailable)
	if !ok || seats < 0 {
		return service.EventInput{}, service.ValidationError{Message: "seats_available must be a whole number of at least 0"}
	}
	return service.EventInput{
		EventCode:        body.EventCode,
		Name:             body.Name,
		Venue:            body.Venue,
		Category:         body.Category,
		StartsAt:         startsAt.UTC(),
		TicketPriceCents: int(math.Round(price * 100)),
		SeatsAvailable:   seats,
	}, nil
}

func (s *Server) createEvent(c *gin.Context) {
	var body eventBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	input, err := parseEventBody(body)
	if err != nil {
		mapError(c, err)
		return
	}
	event, err := s.svc.CreateEvent(c.Request.Context(), input)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toEvent(event))
}

func (s *Server) listEvents(c *gin.Context) {
	events, err := s.svc.ListUpcoming(c.Request.Context())
	if err != nil {
		mapError(c, err)
		return
	}
	out := make([]eventResponse, 0, len(events))
	for _, event := range events {
		out = append(out, toEvent(event))
	}
	c.JSON(http.StatusOK, out)
}

func parseDateBound(value string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", value); err == nil && len(value) == len("2006-01-02") {
		if endOfDay {
			return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.UTC), nil
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func (s *Server) searchEvents(c *gin.Context) {
	query := domain.EventQuery{
		Name:     strings.TrimSpace(c.Query("name")),
		Venue:    strings.TrimSpace(c.Query("venue")),
		Category: strings.TrimSpace(c.Query("category")),
	}
	if value := strings.TrimSpace(c.Query("from")); value != "" {
		parsed, err := parseDateBound(value, false)
		if err != nil {
			writeError(c, http.StatusBadRequest, "from must be YYYY-MM-DD or RFC3339")
			return
		}
		query.From = &parsed
	}
	if value := strings.TrimSpace(c.Query("to")); value != "" {
		parsed, err := parseDateBound(value, true)
		if err != nil {
			writeError(c, http.StatusBadRequest, "to must be YYYY-MM-DD or RFC3339")
			return
		}
		query.To = &parsed
	}
	if value := strings.TrimSpace(c.Query("min_price")); value != "" {
		price, err := strconv.ParseFloat(value, 64)
		if err != nil {
			writeError(c, http.StatusBadRequest, "min_price must be a number")
			return
		}
		cents := int(math.Round(price * 100))
		query.MinPriceCents = &cents
	}
	if value := strings.TrimSpace(c.Query("max_price")); value != "" {
		price, err := strconv.ParseFloat(value, 64)
		if err != nil {
			writeError(c, http.StatusBadRequest, "max_price must be a number")
			return
		}
		cents := int(math.Round(price * 100))
		query.MaxPriceCents = &cents
	}

	events, err := s.svc.SearchEvents(c.Request.Context(), query)
	if err != nil {
		mapError(c, err)
		return
	}
	out := make([]eventResponse, 0, len(events))
	for _, event := range events {
		out = append(out, toEvent(event))
	}
	c.JSON(http.StatusOK, out)
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	return id, err == nil
}

func (s *Server) updateEvent(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		writeError(c, http.StatusNotFound, "event not found")
		return
	}
	var body eventBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	input, err := parseEventBody(body)
	if err != nil {
		mapError(c, err)
		return
	}
	event, err := s.svc.UpdateEvent(c.Request.Context(), id, input)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, toEvent(event))
}

func (s *Server) deleteEvent(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		writeError(c, http.StatusNotFound, "event not found")
		return
	}
	if err := s.svc.DeleteEvent(c.Request.Context(), id); err != nil {
		mapError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) addSeats(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		writeError(c, http.StatusNotFound, "event not found")
		return
	}
	var body struct {
		Seats json.Number `json:"seats"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "seats must be a whole number of at least 1")
		return
	}
	seats, ok := parseWhole(body.Seats)
	if !ok || seats < 1 {
		writeError(c, http.StatusBadRequest, "seats must be a whole number of at least 1")
		return
	}
	event, err := s.svc.AddSeats(c.Request.Context(), id, seats)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, toEvent(event))
}

func (s *Server) book(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		writeError(c, http.StatusNotFound, "event not found")
		return
	}
	var body struct {
		Tickets json.Number `json:"tickets"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "tickets must be a whole number of at least 1")
		return
	}
	tickets, whole := parseWhole(body.Tickets)
	if !whole || tickets < 1 {
		writeError(c, http.StatusBadRequest, "tickets must be a whole number of at least 1")
		return
	}
	booking, err := s.svc.Book(c.Request.Context(), currentUserID(c), id, tickets)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toBooking(booking))
}

func (s *Server) myBookings(c *gin.Context) {
	bookings, err := s.svc.ListMyBookings(c.Request.Context(), currentUserID(c))
	if err != nil {
		mapError(c, err)
		return
	}
	out := make([]bookingResponse, 0, len(bookings))
	for _, booking := range bookings {
		out = append(out, toBooking(booking))
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) cancelBooking(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		writeError(c, http.StatusNotFound, "booking not found")
		return
	}
	booking, err := s.svc.CancelBooking(c.Request.Context(), currentUserID(c), id)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, toBooking(booking))
}
