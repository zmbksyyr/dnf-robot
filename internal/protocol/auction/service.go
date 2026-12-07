package auction

import (
	"context"

	marketproto "robot/internal/protocol/market"
)

type RobotSvc struct{}

func NewRobotSvc() *RobotSvc {
	return &RobotSvc{}
}

func NewSession(host string, port, timeoutMS int, point, registerFirst bool) (*Session, error) {
	return NewMarketDirectAuctionSession(host, port, timeoutMS, point, registerFirst)
}

func NewSessionContext(ctx context.Context, host string, port, timeoutMS int, point, registerFirst bool) (*Session, error) {
	return NewMarketDirectAuctionSessionContext(ctx, host, port, timeoutMS, point, registerFirst)
}

func (rs *RobotSvc) MarketDirectRegisterItem(req MarketDirectRegisterItemRequest) (MarketDirectAuctionResult, error) {
	packet, err := buildDirectRegisterPacket(req)
	if err != nil {
		return MarketDirectAuctionResult{}, err
	}
	return sendDirectAuction(req.Host, directAuctionPort(req.Port, req.Point), req.TimeoutMS, directPrelude(req.Point, req.RegisterFirst), packet, marketproto.DirectResultRegisterItemAG)
}
