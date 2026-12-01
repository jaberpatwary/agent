.DEFAULT_GOAL := help
.PHONY: help start stop status logs epaper epaper-stop epaper-logs host-start host-stop jenkins

PS := powershell.exe -NoProfile -ExecutionPolicy Bypass

help:
	@echo make start       - start database, app, e-paper and n8n - the AI agent then runs every 15 minutes
	@echo make stop        - stop everything so no AI API tokens are used
	@echo make status      - show which containers are running
	@echo make logs        - follow the app log - press Ctrl+C to quit
	@echo make epaper      - start the e-paper alone, with its database - http://localhost:8083/epaper
	@echo make epaper-stop - stop the e-paper only
	@echo make epaper-logs - follow the e-paper log - press Ctrl+C to quit
	@echo make host-start  - resume the hosted Render service
	@echo make host-stop   - suspend the hosted Render service
	@echo make jenkins     - start Jenkins CI/CD on http://localhost:8090

start:
	$(PS) -File scripts/start.ps1

stop:
	$(PS) -File scripts/stop.ps1

status:
	docker compose ps

logs:
	docker compose logs -f app

epaper:
	docker compose up -d --build epaper

epaper-stop:
	docker compose stop epaper

epaper-logs:
	docker compose logs -f epaper

jenkins:
	docker compose --profile ci up -d --build jenkins

host-start:
	$(PS) -File scripts/render-control.ps1 -Action resume

host-stop:
	$(PS) -File scripts/render-control.ps1 -Action suspend
