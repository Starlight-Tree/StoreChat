# 月の予算の通知。止める仕組みではなく、知らせるだけ。

data "google_project" "this" {
  depends_on = [google_project_service.enabled]
}

resource "google_billing_budget" "monthly" {
  count = nonsensitive(var.billing_account_id == null) ? 0 : 1

  billing_account = var.billing_account_id
  display_name    = "storechat"

  budget_filter {
    projects        = ["projects/${data.google_project.this.number}"]
    calendar_period = "MONTH"
  }

  amount {
    specified_amount {
      currency_code = "JPY"
      units         = tostring(var.budget_amount_jpy)
    }
  }

  threshold_rules {
    threshold_percent = 0.5
  }
  threshold_rules {
    threshold_percent = 1.0
  }

  depends_on = [google_project_service.enabled]
}
