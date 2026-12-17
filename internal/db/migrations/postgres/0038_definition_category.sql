-- +goose Up
-- The category of a definition (optional): a word of the team, for example
-- "Product" or "Coupon". A mention of a definition with a category has it
-- before the name: [[Product: Simple product]]. The versions of a case and the
-- changes of a definition keep the category of their time.
alter table definitions add column category text not null default '';
alter table case_version_defs add column category text not null default '';
alter table definition_changes add column category text not null default '';

-- +goose Down
alter table definition_changes drop column category;
alter table case_version_defs drop column category;
alter table definitions drop column category;
