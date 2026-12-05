package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"zoo-go/internal/domain"
)

func (s *Server) previewPricing(w http.ResponseWriter, r *http.Request) {
	var req domain.PricingPreviewRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.OwnerID) == "" {
		req.OwnerID = currentUser(r).ID
	}
	breakdown, err := s.store.PreviewPricing(req)
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, breakdown)
}

func (s *Server) nearbySitters(w http.ResponseWriter, r *http.Request) {
	lat, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lat")), 64)
	if err != nil {
		writeError(w, &httpError{status: http.StatusBadRequest, code: "VALIDATION_ERROR", message: "请提供有效纬度 lat"})
		return
	}
	lng, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lng")), 64)
	if err != nil {
		writeError(w, &httpError{status: http.StatusBadRequest, code: "VALIDATION_ERROR", message: "请提供有效经度 lng"})
		return
	}
	radius, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("radiusKm")), 64)
	sitters, err := s.store.NearbySitters(lat, lng, radius, query(r, "category", ""), s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, sitters)
}

func (s *Server) matchSitters(w http.ResponseWriter, r *http.Request) {
	lat, latErr := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lat")), 64)
	lng, lngErr := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lng")), 64)
	originName := ""
	if latErr != nil || lngErr != nil {
		addr, err := s.store.OwnerAddress(currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		if addr != nil && addr.Latitude != 0 && addr.Longitude != 0 {
			lat, lng = addr.Latitude, addr.Longitude
			originName = addr.LocationName
			if originName == "" {
				originName = addr.Community
			}
		} else {
			writeError(w, &httpError{status: http.StatusBadRequest, code: "ADDRESS_REQUIRED", message: "请先在「我的 → 地址管理」中设置服务地址"})
			return
		}
	}
	result, err := s.store.MatchSitters(lat, lng, query(r, "category", ""), s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	if result.OriginName == "" {
		result.OriginName = originName
	}
	s.writeData(w, result)
}

func (s *Server) sitterReviews(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	// Blind rating privacy: owner ratings & comments are never exposed to the sitter themselves.
	if targetID == currentUser(r).ID {
		s.writeData(w, []domain.Review{})
		return
	}
	reviews, err := s.store.ReviewsForUser(targetID, query(r, "role", "OWNER"), limitQuery(r, 20))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, reviews)
}

func (s *Server) updateSitterProfile(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateSitterProfileRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	sitter, err := s.store.UpdateSitterProfile(currentUser(r).ID, req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, sitter)
}

func (s *Server) openDispute(w http.ResponseWriter, r *http.Request) {
	var req domain.OpenDisputeRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	dispute, err := s.store.OpenDispute(r.PathValue("id"), currentUser(r).ID, req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeDataStatus(w, http.StatusCreated, dispute)
}

func (s *Server) orderMessages(w http.ResponseWriter, r *http.Request) {
	messages, err := s.store.OrderMessages(r.PathValue("id"), currentUser(r).ID, limitQuery(r, 100))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, messages)
}

func (s *Server) sendOrderMessage(w http.ResponseWriter, r *http.Request) {
	var req domain.SendOrderMessageRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	msg, err := s.store.SendOrderMessage(r.PathValue("id"), currentUser(r).ID, req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeDataStatus(w, http.StatusCreated, msg)
}

func (s *Server) adminFeeRules(w http.ResponseWriter, _ *http.Request) {
	rules, err := s.store.FeeRules()
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, rules)
}

func (s *Server) adminUpdateFeeRule(w http.ResponseWriter, r *http.Request) {
	var req domain.FeeRule
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	rule, err := s.store.UpdateFeeRule(req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("FEE_RULE_UPDATED", "fee_rule", rule.ServiceCategory, "更新双边服务费率配置")
	s.writeData(w, rule)
}

func (s *Server) adminUpdateEarlyBird(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateEarlyBirdRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	userID := r.PathValue("id")
	if err := s.store.SetSitterEarlyBird(userID, req.Enabled, req.Quota, s.now()); err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("SITTER_EARLY_BIRD_UPDATED", "user", userID, "调整早鸟 0 佣金资格")
	s.writeData(w, map[string]bool{"ok": true})
}

func (s *Server) adminDisputes(w http.ResponseWriter, r *http.Request) {
	disputes, err := s.store.ListDisputes(query(r, "status", domain.DisputeOpen), limitQuery(r, 100))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, disputes)
}

func (s *Server) adminResolveDispute(w http.ResponseWriter, r *http.Request) {
	var req domain.ResolveDisputeRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	disputeID := r.PathValue("id")
	dispute, err := s.store.ResolveDispute(disputeID, "admin", req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("DISPUTE_RESOLVED", "dispute", disputeID, req.Action+": "+req.Resolution)
	s.writeData(w, dispute)
}

func (s *Server) adminSettlements(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.ListSettlements(query(r, "status", "ALL"), limitQuery(r, 100))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, records)
}

func (s *Server) adminSettleManual(w http.ResponseWriter, r *http.Request) {
	var req domain.SettleManualRequest
	if err := decodeOptional(r, &req); err != nil {
		writeError(w, err)
		return
	}
	settlementID := r.PathValue("id")
	claimed, err := s.store.ClaimSettlement(settlementID, "MANUAL_LEDGER", s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	if claimed.Status == domain.SettlementSettled {
		s.writeData(w, claimed)
		return
	}
	settled, err := s.store.CompleteSettlement(claimed.ID, "MANUAL_LEDGER", req.ChannelOrderID, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("SETTLEMENT_COMPLETED", "settlement", settled.ID, req.Note)
	s.writeData(w, settled)
}

func (s *Server) adminWithdrawals(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.ListWithdrawals(query(r, "status", "ALL"), limitQuery(r, 100))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeData(w, records)
}

func (s *Server) adminProcessWithdrawal(w http.ResponseWriter, r *http.Request) {
	var req domain.ProcessWithdrawalRequest
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	withdrawalID := r.PathValue("id")
	record, err := s.store.ProcessWithdrawal(withdrawalID, "admin", req, s.now())
	if err != nil {
		writeError(w, err)
		return
	}
	s.recordAdminAudit("WITHDRAWAL_"+strings.ToUpper(strings.TrimSpace(req.Action)), "withdrawal", record.ID, req.Note)
	s.writeData(w, record)
}
