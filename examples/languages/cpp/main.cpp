// Uses the code generated into db/ by: generate_db -driver sqlite -lang cpp
#include <ctime>
#include <iostream>
#include <string>

#include "db/all_tables.hpp"

int main(int argc, char** argv) {
    const std::string file = argc > 1 ? argv[1] : "../shop.db";
    soci::session Db("sqlite3://db=" + file);

    std::time_t now = std::time(nullptr);

    // Upsert on the unique email: running the example again updates Ann.
    shop::Customers ann;
    ann.name = "Ann";
    ann.email = "ann@example.com";
    ann.vip = true;
    ann.created_at = *std::gmtime(&now);
    shop::customers::upsert(Db, ann);
    ann = shop::customers::select(Db, "email = :e", [](auto& B) { B(std::string("ann@example.com")); }).at(0);

    shop::Orders order;
    order.customer_id = ann.id;
    order.total = 145.0;
    order.note = std::string("gift wrap");
    const auto id = shop::orders::insert(Db, order);
    std::cout << "C++: new order " << id << " for customer " << ann.id << "\n";

    auto found = shop::orders::find(Db, id);
    found->shipped_at = *std::gmtime(&now);
    shop::orders::update(Db, *found);

    auto big = shop::orders::select(Db, "total > :min ORDER BY id DESC", [](auto& B) { B(100.0); });
    std::cout << "C++: " << big.size() << " orders over 100, last shipped: " << std::boolalpha
              << big.at(0).shipped_at.has_value() << "\n";
}
