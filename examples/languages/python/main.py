"""Uses the code generated into shop_db/ by: generate_db -driver sqlite -lang python"""

import contextlib
import datetime
import sqlite3
import sys

from shop_db import Customers, CustomersRepository, Orders, OrdersRepository

with contextlib.closing(sqlite3.connect(sys.argv[1] if len(sys.argv) > 1 else "../shop.db")) as conn:
    customers = CustomersRepository(conn)
    orders = OrdersRepository(conn)
    now = datetime.datetime.now(datetime.UTC).replace(tzinfo=None)

    # Upsert on the unique email: running the example again updates Ann.
    customers.upsert(Customers(name="Ann", email="ann@example.com", vip=True, created_at=now))
    ann = customers.select("email = :email", {"email": "ann@example.com"})[0]
    assert ann.id is not None

    order_id = orders.insert(Orders(customer_id=ann.id, total=145.00, note="gift wrap"))
    print(f"Python: new order {order_id} for customer {ann.id}")

    order = orders.find(order_id)
    assert order is not None, "order not found"
    order.shipped_at = now
    orders.update(order)
    conn.commit()

    big = orders.select("total > :min ORDER BY id DESC", {"min": 100})
    print(f"Python: {len(big)} orders over 100, last shipped: {big[0].shipped_at is not None}")
