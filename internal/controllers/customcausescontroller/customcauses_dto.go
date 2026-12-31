package customcausescontroller

type CreateCustomCausesRequest struct {
	Name string `json:"name" binding:"required"`
}
