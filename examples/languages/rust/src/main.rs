//! Uses the code generated into src/db by: generate_db -driver sqlite -lang rust
mod db;

use db::{customers, orders};

#[tokio::main]
async fn main() -> Result<(), sqlx::Error> {
    let file = std::env::args().nth(1).unwrap_or_else(|| "../shop.db".into());
    let pool = sqlx::SqlitePool::connect(&format!("sqlite://{file}")).await?;

    // Upsert on the unique email: running the example again updates Ann.
    let ann = customers::Customers {
        id: 0,
        name: "Ann".into(),
        email: "ann@example.com".into(),
        vip: true,
        created_at: chrono::Utc::now().naive_utc(),
    };
    customers::upsert(&pool, &ann).await?;
    let ann: customers::Customers = sqlx::query_as(&format!("{} WHERE email = ?", customers::SELECT_SQL))
        .bind("ann@example.com")
        .fetch_one(&pool)
        .await?;

    let order = orders::Orders { id: 0, customer_id: ann.id, total: 145.0, note: Some("gift wrap".into()), shipped_at: None };
    let id = orders::insert(&pool, &order).await?;
    println!("Rust: new order {id} for customer {}", ann.id);

    let mut order = orders::find(&pool, id).await?.expect("order");
    order.shipped_at = Some(chrono::Utc::now().naive_utc());
    orders::update(&pool, &order).await?;

    let big: Vec<orders::Orders> = sqlx::query_as(&format!("{} WHERE total > ? ORDER BY id DESC", orders::SELECT_SQL))
        .bind(100)
        .fetch_all(&pool)
        .await?;
    println!("Rust: {} orders over 100, last shipped: {}", big.len(), big[0].shipped_at.is_some());
    Ok(())
}
