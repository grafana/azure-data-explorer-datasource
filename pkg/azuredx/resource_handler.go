package azuredx

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/grafana/azure-data-explorer-datasource/pkg/azuredx/helpers"
	"github.com/grafana/azure-data-explorer-datasource/pkg/azuredx/models"
)

func (adx *AzureDataExplorer) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/databases", adx.getDatabases)
	mux.HandleFunc("/schema", adx.getSchema)
	mux.HandleFunc("/clusters", adx.getClusters)
}

const ManagementApiPath = "/v1/rest/mgmt"

func (adx *AzureDataExplorer) getSchema(rw http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		respondWithError(rw, http.StatusMethodNotAllowed, "Invalid method", nil)
		return
	}

	body, err := io.ReadAll(req.Body)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}

	var cluster struct {
		ClusterUri string `json:"clusterUri,omitempty"`
		Database   string `json:"database,omitempty"`
	}

	err = json.Unmarshal(body, &cluster)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}

	if cluster.ClusterUri == "" && adx.settings != nil {
		cluster.ClusterUri = adx.settings.ClusterURL
	}

	query := ".show databases schema as json"

	if cluster.Database != "" {
		query = fmt.Sprintf(".show databases (['%s']) schema as json", cluster.Database)
	}
	payload := models.RequestPayload{
		CSL:         query,
		QuerySource: "schema",
	}

	sanitized, err := helpers.SanitizeClusterUri(cluster.ClusterUri)
	if err != nil {
		respondWithError(rw, http.StatusBadRequest, "Invalid clusterUri", err)
		return
	}
	application := adx.settings.Application
	// Default to not sending the user request headers for schema requests
	response, err := adx.client.KustoRequest(req.Context(), sanitized, ManagementApiPath, payload, false, application)
	if err != nil {
		respondWithError(rw, http.StatusInternalServerError, "Azure query unsuccessful", err)
		return
	}

	rw.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(rw).Encode(response)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}
}

func (adx *AzureDataExplorer) getDatabases(rw http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		respondWithError(rw, http.StatusMethodNotAllowed, "Invalid method", nil)
		return
	}

	body, err := io.ReadAll(req.Body)

	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}

	var cluster struct {
		ClusterUri string `json:"clusterUri,omitempty"`
	}

	err = json.Unmarshal(body, &cluster)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}

	if cluster.ClusterUri == "" && adx.settings != nil {
		cluster.ClusterUri = adx.settings.ClusterURL
	}

	payload := models.RequestPayload{
		CSL: ".show databases",
	}

	sanitized, err := helpers.SanitizeClusterUri(cluster.ClusterUri)
	if err != nil {
		respondWithError(rw, http.StatusBadRequest, "Invalid clusterUri", err)
		return
	}
	application := adx.settings.Application
	// Default to not sending the user request headers for schema requests
	response, err := adx.client.KustoRequest(req.Context(), sanitized, ManagementApiPath, payload, false, application)
	if err != nil {
		respondWithError(rw, http.StatusInternalServerError, "Azure query unsuccessful", err)
		return
	}

	rw.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(rw).Encode(response)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}
}

func (adx *AzureDataExplorer) getClusters(rw http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		respondWithError(rw, http.StatusMethodNotAllowed, "Invalid method", nil)
		return
	}

	payload := models.ARGRequestPayload{Query: "resources | where type == \"microsoft.kusto/clusters\""}

	headers := map[string]string{}

	clusters, err := adx.client.ARGClusterRequest(req.Context(), payload, headers)
	if err != nil {
		respondWithError(rw, http.StatusInternalServerError, "Azure query unsuccessful", err)
		return
	}

	if adx.settings.ClusterURL != "" {
		sanitized, err := helpers.SanitizeClusterUri(adx.settings.ClusterURL)
		if err != nil {
			respondWithError(rw, http.StatusBadRequest, "Invalid clusterUri", err)
			return
		}

		clusters = addClusterFromSettings(clusters, sanitized)
	}

	rw.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(rw).Encode(clusters)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}
}

// addClusterFromSettings Check to see if cluster URL from settings was found in results. If found, move it to the front of the list
// if not found, add it to the front of the list
func addClusterFromSettings(clusters []models.ClusterOption, clusterURL string) []models.ClusterOption {
	for i, v := range clusters {
		if v.Uri == clusterURL {
			removeFound := append(clusters[:i], clusters[i+1:]...)
			return append([]models.ClusterOption{v}, removeFound...)
		}
	}
	clusterName := strings.Split(strings.Split(clusterURL, "//")[1], ".")[0]
	return append([]models.ClusterOption{{Name: clusterName, Uri: clusterURL}}, clusters...)
}

func respondWithError(rw http.ResponseWriter, code int, message string, err error) {
	httpError := models.NewHttpError(message, code, err)
	response, err := json.Marshal(httpError)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
		return
	}
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(code)
	_, err = rw.Write(response)
	if err != nil {
		rw.WriteHeader(http.StatusInternalServerError)
	}
}
