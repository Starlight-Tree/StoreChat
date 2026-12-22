"""改良サイクルの規則（evals/cycle/rules.py。docs/adr/0056-improvement-cycle.md）。

採否の規則・探索用と確認用の分け方・書き換えさせない物の検査・実行の上限。どれも、サイクルが自分で緩められてはいけない決まり。
"""
import pytest

from cycle import rules


def rmsse(a, b, c):
    """探索用の起点 731・912・1040 の RMSSE。"""
    return {731: a, 912: b, 1040: c}


# --- 探索用と確認用の分け方 ---

def test_search_and_confirm_origins_do_not_overlap():
    assert set(rules.SEARCH_ORIGINS).isdisjoint(rules.CONFIRM_ORIGINS)


def test_origins_match_the_forecast_comparison():
    assert sorted(rules.SEARCH_ORIGINS + rules.CONFIRM_ORIGINS) == [731, 821, 912, 1004, 1040, 1068]


# --- 採否の規則（予測） ---

def test_keep_when_better_on_most_origins_and_gain_is_large_enough():
    result = rules.decide(candidate=rmsse(0.74, 0.74, 0.75), best=rmsse(0.75, 0.75, 0.75))
    assert result.keep is True


def test_discard_when_the_mean_gain_is_below_the_threshold():
    result = rules.decide(candidate=rmsse(0.748, 0.748, 0.748), best=rmsse(0.750, 0.750, 0.750))  # 0.002 の改善
    assert result.keep is False
    assert "0.005" in result.reason


def test_discard_when_better_on_only_one_origin_even_if_the_mean_gain_is_large():
    result = rules.decide(candidate=rmsse(0.60, 0.80, 0.80), best=rmsse(0.75, 0.75, 0.75))  # 平均は 0.017 良いが、良いのは 1 起点だけ
    assert result.keep is False
    assert "過半" in result.reason


def test_equal_scores_are_not_an_improvement():
    result = rules.decide(candidate=rmsse(0.75, 0.75, 0.75), best=rmsse(0.75, 0.75, 0.75))
    assert result.keep is False


def test_decide_refuses_confirm_origins():
    with pytest.raises(ValueError, match="確認用"):
        rules.decide(candidate={731: 0.7, 912: 0.7, 821: 0.7}, best={731: 0.8, 912: 0.8, 821: 0.8})


def test_decide_refuses_mismatched_origins():
    with pytest.raises(ValueError, match="起点"):
        rules.decide(candidate={731: 0.7, 912: 0.7}, best=rmsse(0.8, 0.8, 0.8))


# --- 書き換えさせない物 ---

def test_protected_files_unchanged(tmp_path):
    main, work = tmp_path / "main", tmp_path / "work"
    for root in (main, work):
        (root / "evals").mkdir(parents=True)
        (root / "evals" / "judging.py").write_text("same")
    assert rules.protected_changed(main, work, ["evals/judging.py"]) == []


def test_protected_file_edited_is_reported(tmp_path):
    main, work = tmp_path / "main", tmp_path / "work"
    for root in (main, work):
        (root / "evals").mkdir(parents=True)
    (main / "evals" / "judging.py").write_text("original")
    (work / "evals" / "judging.py").write_text("edited to pass")
    assert rules.protected_changed(main, work, ["evals/judging.py"]) == ["evals/judging.py"]


def test_protected_file_deleted_is_reported(tmp_path):
    main, work = tmp_path / "main", tmp_path / "work"
    (main / "evals").mkdir(parents=True)
    (work / "evals").mkdir(parents=True)
    (main / "evals" / "cases.json").write_text("[]")
    assert rules.protected_changed(main, work, ["evals/cases.json"]) == ["evals/cases.json"]


def test_default_protected_files_cover_the_scoring_definition():
    assert {"evals/forecast/compare.py", "forecaster/metrics.py", "evals/judging.py", "evals/cases.json"} <= set(rules.PROTECTED_FILES)


# --- 実行の上限 ---

def test_budget_allows_until_the_experiment_limit():
    budget = rules.Budget(max_experiments=2, max_seconds=1000, max_cost=10.0)
    assert budget.allow() is True
    budget.record(seconds=10, cost=0.1)
    assert budget.allow() is True
    budget.record(seconds=10, cost=0.1)
    assert budget.allow() is False


def test_budget_stops_when_the_cost_limit_is_reached():
    budget = rules.Budget(max_experiments=100, max_seconds=1000, max_cost=1.0)
    budget.record(seconds=1, cost=1.0)
    assert budget.allow() is False


def test_budget_stops_when_the_time_limit_is_reached():
    budget = rules.Budget(max_experiments=100, max_seconds=60, max_cost=10.0)
    budget.record(seconds=61, cost=0.0)
    assert budget.allow() is False


def test_budget_reports_why_it_stopped():
    budget = rules.Budget(max_experiments=100, max_seconds=1000, max_cost=1.0)
    budget.record(seconds=1, cost=2.0)
    assert "費用" in budget.stop_reason()
